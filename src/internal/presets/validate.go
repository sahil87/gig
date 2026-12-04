package presets

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/roles"
)

const (
	effortRefusalFormat    = "roles.%s.effort: CLI %q does not offer effort %q (offers: %s)%s"
	modelEffortsHintFormat = "; gig models %s lists each model's efforts"
)

// nsEntry is a preset in the namespace a write is validated against.
type nsEntry struct {
	preset Preset
	user   bool // a user preset (the ones gig writes), as opposed to shipped
}

// namespace is what a user preset may extend, as it would be after the write:
// the user's presets and the shipped ones. A preset defined only in a repo's
// gig.yaml is deliberately absent, because user-level files apply in every
// directory.
type namespace map[string]*nsEntry

func (ns namespace) get(name string) (Preset, bool) {
	e, ok := ns[name]
	if !ok {
		return Preset{}, false
	}
	return e.preset, true
}

func (ns namespace) setUser(name string, p Preset) { ns[name] = &nsEntry{p, true} }

// writeNamespace returns a copy of the user and shipped presets.
func (s *Set) writeNamespace() namespace {
	ns := namespace{}
	for name, e := range s.entries {
		if e.source != SourceRepo {
			ns[name] = &nsEntry{e.preset.clone(), e.source == SourceUser}
		}
	}
	return ns
}

// reaches reports whether following `extends` from name leads to target.
func (ns namespace) reaches(name, target string) bool {
	seen := map[string]bool{}
	for cur := name; !seen[cur]; {
		seen[cur] = true
		p, ok := ns.get(cur)
		if !ok || p.Extends == "" {
			return false
		}
		if cur = p.Extends; cur == target {
			return true
		}
	}
	return false
}

// dependents lists the user presets (other than name) whose chain passes
// through name, sorted.
func (ns namespace) dependents(name string) []string {
	var out []string
	for _, d := range sortedNames(ns) {
		if d != name && ns[d].user && ns.reaches(d, name) {
			out = append(out, d)
		}
	}
	return out
}

// check validates the user preset p about to be written under name; ns already
// holds p under name. Malformed input is a usage error (exit 2); a well-formed
// value that refers to something missing or forbidden is an operational error
// (exit 1). Nothing is written by a failing check.
func (ed *Editor) check(name string, p Preset, ns namespace) error {
	if err := checkMalformed(name, p); err != nil {
		return err
	}
	if isShippedName(name) {
		return envelope.FieldError(envelope.CodeOperational, fieldName, "%q is a shipped preset and cannot be changed", name)
	}
	if err := ed.checkReferences(p); err != nil {
		return err
	}
	if err := ed.checkExtends(name, p, ns); err != nil {
		return envelope.FieldError(envelope.CodeOperational, fieldExtends, "%v", err)
	}
	return ed.checkEffort(name, ns)
}

// checkName validates a preset name without assigning it to a write field.
func checkName(name string) error {
	if !roles.ValidName(name) {
		return envelope.Usage("invalid preset name %q (letters, digits, _ and -; at most 64 characters, not starting with -)", name)
	}
	return nil
}

// checkMalformed covers what is wrong with the input itself.
func checkMalformed(name string, p Preset) error {
	if err := checkName(name); err != nil {
		return envelope.FieldError(envelope.CodeUsage, fieldName, "%v", err)
	}
	if err := p.checkStructure(); err != nil {
		return err
	}
	for _, r := range roleNames(p.Roles) {
		if err := checkModel(r, p.Roles[r].Model); err != nil {
			return err
		}
	}
	return nil
}

func checkModel(role, model string) error {
	field := roleField(role, FieldModel)
	if strings.ContainsAny(model, "\r\n") {
		return envelope.FieldError(envelope.CodeUsage, field, "%s must be one line", field)
	}
	if n := utf8.RuneCountInString(model); n > MaxModelLen {
		return envelope.FieldError(envelope.CodeUsage, field, "%s is %d characters; the limit is %d", field, n, MaxModelLen)
	}
	return nil
}

// checkReferences covers the roles and CLIs a preset names.
func (ed *Editor) checkReferences(p Preset) error {
	for _, r := range roleNames(p.Roles) {
		if !ed.knownRole(r) {
			field := roleFieldPrefix + r
			return envelope.FieldError(envelope.CodeOperational, field, "%s: %q is not a known role (known: %s)",
				field, r, strings.Join(ed.knownRoles(), ", "))
		}
		if cli := p.Roles[r].CLI; cli != "" {
			if _, err := ed.CLIs.Lookup(cli); err != nil {
				field := roleField(r, FieldCLI)
				return envelope.FieldError(envelope.CodeOperational, field, "%s: %v", field, err)
			}
		}
	}
	return nil
}

// checkExtends covers the parent: it must be a user or shipped preset, the
// chain must not loop or be too long, and neither may the chains of the user
// presets that already extend this one.
func (ed *Editor) checkExtends(name string, p Preset, ns namespace) error {
	if p.Extends != "" {
		if _, ok := ns.get(p.Extends); !ok {
			return ed.missingParent(p.Extends, ns)
		}
	}
	if _, err := chainOf(name, ns.get); err != nil {
		return err
	}
	for _, d := range ns.dependents(name) {
		_, err := chainOf(d, ns.get)
		if isChainKind(err, chainCycle) || isChainKind(err, chainTooLong) {
			return fmt.Errorf("preset %q would become unusable: %v", d, err)
		}
	}
	return nil
}

func (ed *Editor) missingParent(parent string, ns namespace) error {
	if e, ok := ed.Presets.entries[parent]; ok && e.source == SourceRepo {
		return fmt.Errorf("preset %q is defined only in %s; user presets can extend only user or shipped presets", parent, e.path)
	}
	return fmt.Errorf("extends unknown preset %q (known: %s)", parent, strings.Join(sortedNames(ns), ", "))
}

// checkEffort checks each effort of the flattened preset against its role's
// effective CLI and model.
func (ed *Editor) checkEffort(name string, ns namespace) error {
	flat, err := flatten(name, ns.get)
	if err != nil {
		return err
	}
	for _, r := range roleNames(flat.Roles) {
		pick := flat.Roles[r]
		if pick.Effort == "" {
			continue
		}
		cli := flat.CLIFor(r)
		if cli == "" {
			cli = DefaultCLI
		}
		if err := ed.checkEffortFor(r, cli, pick); err != nil {
			return err
		}
	}
	return nil
}

func (ed *Editor) checkEffortFor(role, cli string, pick RolePick) error {
	def, err := ed.CLIs.Lookup(cli)
	if err != nil {
		return nil // an inherited CLI with no definition surfaces at resolve time
	}
	if len(def.Can.Effort) == 0 || slices.Contains(def.Can.Effort, pick.Effort) {
		return nil
	}

	var modelEfforts []string
	if ed.ModelEfforts != nil {
		model := pick.Model
		if model == "" {
			model = def.RoleEntry(role).Model
		}
		if model != "" {
			modelEfforts = ed.ModelEfforts(def, model)
		}
	}
	if slices.Contains(modelEfforts, pick.Effort) {
		return nil
	}
	return effortRefusal(def, role, pick.Effort, modelEfforts)
}

func effortRefusal(def *clis.Definition, role, effort string, modelEfforts []string) error {
	offers := EffortOffers(def, modelEfforts)
	hint := ""
	if def.Discover.Configured() {
		hint = fmt.Sprintf(modelEffortsHintFormat, def.Name)
	}
	return envelope.FieldError(envelope.CodeOperational, roleField(role, FieldEffort), effortRefusalFormat,
		role, def.Name, effort, strings.Join(offers, ", "), hint)
}

// EffortOffers lists the CLI's effort levels followed by any model-specific
// additions, in their original order. The returned slice is never nil.
func EffortOffers(def *clis.Definition, modelEfforts []string) []string {
	offers := append([]string{}, def.Can.Effort...)
	for _, value := range modelEfforts {
		if !slices.Contains(offers, value) {
			offers = append(offers, value)
		}
	}
	return offers
}
