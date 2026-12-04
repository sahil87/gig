package presets

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/roles"
)

// Editor writes user presets and the machine default. Every operation checks
// what it is about to write first and replaces files atomically, so a refused
// or failed write changes nothing. gig never writes a repo's gig.yaml.
type Editor struct {
	Root         string
	Presets      *Set
	CLIs         *clis.Set
	Roles        RoleRegistry                            // nil: only the shipped roles are known
	ModelEfforts func(*clis.Definition, string) []string // nil: only can.effort is checked
}

// RoleRegistry says which roles a preset may assign: the shipped roles and
// those tools registered.
type RoleRegistry interface {
	Known(name string) bool
	RegisteredNames() []string // sorted
}

// knownRole reports whether a preset may assign role.
func (ed *Editor) knownRole(role string) bool {
	if ed.Roles != nil {
		return ed.Roles.Known(role)
	}
	return roles.IsShipped(role)
}

// knownRoles lists the roles a preset may assign: shipped first, then the
// registered ones.
func (ed *Editor) knownRoles() []string {
	known := append([]string{}, roles.Shipped...)
	if ed.Roles != nil {
		known = append(known, ed.Roles.RegisteredNames()...)
	}
	return known
}

// Written describes a stored or checked user preset.
type Written struct {
	View     View
	Warnings []string

	movedFrom string
	repointed map[string]Preset
}

// Preset names that exist only as a hint in messages.
const hintCopy = "run `gig preset cp %s <new>` to make an editable copy"

func (ed *Editor) userPath(name string) string {
	return filepath.Join(ed.Root, userDirName, name+fileExt)
}

// userEntry returns the user preset called name as it is stored.
func (ed *Editor) userEntry(name string) (*entry, bool) {
	e, ok := ed.Presets.entries[name]
	return e, ok && e.source == SourceUser
}

// userExists reports whether a user preset file exists for name, valid or not.
func (ed *Editor) userExists(name string) bool {
	if _, ok := ed.userEntry(name); ok {
		return true
	}
	return isFile(ed.userPath(name))
}

// store writes p as the user preset name.
func (ed *Editor) store(name string, p Preset) (Written, error) {
	p.normalize()
	data, err := Marshal(p)
	if err != nil {
		return Written{}, err
	}
	w := ed.written(name, p)
	if err := config.AtomicWrite(w.View.Path, data); err != nil {
		return Written{}, fmt.Errorf("cannot write %s: %w", w.View.Path, err)
	}
	return w, nil
}

func (ed *Editor) written(name string, p Preset) Written {
	entry := Entry{name, SourceUser, ed.userPath(name), p}
	return Written{View: entry.View(ed.Presets.IsDefault(name))}
}

// put validates p as the user preset name and optionally writes it.
func (ed *Editor) put(name string, p Preset, checkOnly bool) (Written, error) {
	p = p.clone()
	p.normalize()
	ns := ed.Presets.writeNamespace()
	ns.setUser(name, p)
	if err := ed.check(name, p, ns); err != nil {
		return Written{}, err
	}
	if checkOnly {
		return ed.written(name, p), nil
	}
	return ed.store(name, p)
}

// Put creates or replaces the user preset name wholesale.
func (ed *Editor) Put(name string, p Preset) (Written, error) { return ed.put(name, p, false) }

// Check validates the replacement of the user preset name without saving it.
func (ed *Editor) Check(name string, p Preset) (Written, error) { return ed.put(name, p, true) }

// editable returns the user preset name as stored (empty when it does not
// exist yet) after refusing names that cannot be edited.
func (ed *Editor) editable(name string) (Preset, error) {
	if !roles.ValidName(name) {
		return Preset{}, checkMalformed(name, Preset{})
	}
	if isShippedName(name) {
		return Preset{}, envelope.FieldError(envelope.CodeOperational, fieldName,
			"%q is a shipped preset and cannot be changed; "+hintCopy, name, name)
	}
	if e, ok := ed.userEntry(name); ok {
		return e.preset.clone(), nil
	}
	return Preset{Roles: map[string]RolePick{}}, nil
}

// SetField sets one field of the user preset name, creating it when missing.
func (ed *Editor) SetField(name, path, value string) (Written, error) {
	f, err := ParseField(path)
	if err != nil {
		return Written{}, err
	}
	if value == "" {
		return Written{}, f.emptyValue()
	}
	p, err := ed.editable(name)
	if err != nil {
		return Written{}, err
	}
	f.apply(&p, value)
	return ed.Put(name, p)
}

// UnsetField removes one field of the user preset name, creating the preset
// when missing; a role left with no fields is removed.
func (ed *Editor) UnsetField(name, path string) (Written, error) {
	f, err := ParseField(path)
	if err != nil {
		return Written{}, err
	}
	p, err := ed.editable(name)
	if err != nil {
		return Written{}, err
	}
	f.clear(&p)
	return ed.Put(name, p)
}

const copyDescriptionPrefix = "Copy of "

// Copy copies a preset's raw roles and parent into a new user preset. A nil
// description selects the default description.
func (ed *Editor) Copy(from, to string, description *string) (Written, error) {
	if description != nil && *description == "" {
		return Written{}, (Field{top: fieldDescription}).emptyValue()
	}
	if err := checkMalformed(to, Preset{}); err != nil {
		return Written{}, err
	}
	src, ok := ed.Presets.Entry(from)
	if !ok {
		return Written{}, ed.Presets.UnknownError(from)
	}
	if err := ed.checkNewName(to); err != nil {
		return Written{}, err
	}
	p := src.Preset
	p.Description = copyDescriptionPrefix + from
	if description != nil {
		p.Description = *description
	}
	return ed.Put(to, p)
}

// checkNewName refuses a target that is a shipped name or an existing user preset.
func (ed *Editor) checkNewName(name string) error {
	if isShippedName(name) {
		return envelope.FieldError(envelope.CodeOperational, fieldName, "%q is a shipped preset name and cannot be used", name)
	}
	if ed.userExists(name) {
		return envelope.FieldError(envelope.CodeOperational, fieldName, "user preset %q already exists", name)
	}
	return nil
}

// userSource returns the user preset name, refusing shipped, repo-only and
// missing ones with the reason, for the operations that change or remove it.
func (ed *Editor) userSource(name, verb string) (*entry, error) {
	if isShippedName(name) {
		return nil, fmt.Errorf("%q is a shipped preset and cannot be %s", name, verb)
	}
	if e, ok := ed.userEntry(name); ok {
		return e, nil
	}
	if e, ok := ed.Presets.entries[name]; ok && e.source == SourceRepo {
		return nil, fmt.Errorf("preset %q is defined only in %s, which gig never edits; it cannot be %s", name, e.path, verb)
	}
	return nil, ed.Presets.UnknownError(name)
}

// Move renames the user preset from to to, repointing the machine default and
// the `extends` of every user preset that named it.
func (ed *Editor) Move(from, to string) (Written, error) {
	if err := checkMalformed(to, Preset{}); err != nil {
		return Written{}, err
	}
	if err := checkMalformed(from, Preset{}); err != nil {
		return Written{}, err
	}
	src, err := ed.userSource(from, "renamed")
	if err != nil {
		return Written{}, err
	}
	if err := ed.checkNewName(to); err != nil {
		return Written{}, err
	}
	ns := ed.Presets.writeNamespace()
	delete(ns, from)
	moved := src.preset.clone()
	ns.setUser(to, moved)
	repointed := ed.repoint(ns, from, to)
	if err := ed.check(to, moved, ns); err != nil {
		return Written{}, err
	}
	return ed.commitMove(from, to, moved, repointed)
}

// repoint rewrites, in ns, the `extends` of every user preset naming from to
// name to, and returns the presets it changed.
func (ed *Editor) repoint(ns namespace, from, to string) map[string]Preset {
	changed := map[string]Preset{}
	for name, e := range ed.Presets.entries {
		if e.source == SourceUser && e.preset.Extends == from && name != from {
			p := e.preset.clone()
			p.Extends = to
			ns.setUser(name, p)
			changed[name] = p
		}
	}
	return changed
}

// commitMove writes the new file, repoints the references, then removes the old file.
func (ed *Editor) commitMove(from, to string, moved Preset, repointed map[string]Preset) (Written, error) {
	wasDefault := ed.Presets.IsDefault(from)
	w, err := ed.store(to, moved)
	if err != nil {
		return Written{}, err
	}
	for _, name := range sortedNames(repointed) {
		if _, err := ed.store(name, repointed[name]); err != nil {
			return Written{}, err
		}
	}
	if wasDefault {
		if err := config.WriteMachinePreset(ed.Root, to); err != nil {
			return Written{}, err
		}
		w.View.Default = true
	}
	if err := os.Remove(ed.userPath(from)); err != nil {
		return Written{}, err
	}
	w.movedFrom, w.repointed = from, repointed
	return w, nil
}

// Remove deletes the user preset name. It refuses while another user preset
// extends it, and clears the machine default (with a warning) when that named it.
func (ed *Editor) Remove(name string) ([]string, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	if isShippedName(name) || !ed.userExists(name) {
		_, err := ed.userSource(name, "removed") // always an error here: it says why
		return nil, err
	}
	if extenders := ed.extenders(name); len(extenders) > 0 {
		return nil, fmt.Errorf("preset %q is extended by user preset(s) %s; remove or change them first", name, strings.Join(extenders, ", "))
	}
	if err := os.Remove(ed.userPath(name)); err != nil {
		return nil, err
	}
	if !ed.Presets.IsDefault(name) {
		return nil, nil
	}
	if _, err := config.ClearMachine(ed.Root); err != nil {
		return nil, err
	}
	return []string{fmt.Sprintf("machine default %q cleared", name)}, nil
}

// extenders lists the user presets that name `name` as their parent, sorted.
func (ed *Editor) extenders(name string) []string {
	var out []string
	for n, e := range ed.Presets.entries {
		if e.source == SourceUser && e.preset.Extends == name {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// Use makes name the machine default. It must be a usable user or shipped
// preset: the machine default applies in every directory, and a preset defined
// only in one repo's gig.yaml exists only there.
func (ed *Editor) Use(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	e, ok := ed.Presets.Entry(name)
	if !ok {
		return ed.Presets.UnknownError(name)
	}
	if e.Source == SourceRepo {
		return fmt.Errorf("preset %q is defined only in %s; the machine default must be a user or shipped preset", name, e.Path)
	}
	if err := config.WriteMachinePreset(ed.Root, name); err != nil {
		return fmt.Errorf("cannot write %s: %w", config.MachinePath(ed.Root), err)
	}
	return nil
}

// ClearUse removes the machine default; it succeeds when there is none.
func (ed *Editor) ClearUse() error {
	_, err := config.ClearMachine(ed.Root)
	return err
}
