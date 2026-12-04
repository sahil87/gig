package presets

import (
	"strings"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/roles"
)

// Top-level fields `set` and `unset` accept besides <role>.<field>.
const (
	fieldDescription = "description"
	fieldExtends     = "extends"
)

// Field names one editable value of a preset: its description, its parent, or
// one field of one role.
type Field struct {
	top  string // fieldDescription or fieldExtends; empty for a role field
	role string
	name string // FieldCLI, FieldModel or FieldEffort
}

// FieldPaths lists editable fields, with the role fields in the given order.
func FieldPaths(roles []string) []string {
	paths := []string{fieldDescription, fieldExtends}
	for _, role := range roles {
		paths = append(paths, role+"."+FieldCLI, role+"."+FieldModel, role+"."+FieldEffort)
	}
	return paths
}

// ParseField parses the path `set` and `unset` take: `description`, `extends`
// or `<role>.<cli|model|effort>`. Anything else is a usage error.
func ParseField(path string) (Field, error) {
	switch path {
	case fieldDescription, fieldExtends:
		return Field{top: path}, nil
	}
	role, name, ok := strings.Cut(path, ".")
	if !ok || strings.Contains(name, ".") {
		return Field{}, badField(path)
	}
	switch name {
	case FieldCLI, FieldModel, FieldEffort:
	default:
		return Field{}, badField(path)
	}
	if !roles.ValidName(role) {
		return Field{}, envelope.Usage("invalid role name %q in field %q", role, path)
	}
	return Field{role: role, name: name}, nil
}

func badField(path string) error {
	return envelope.Usage("invalid field %q (use description, extends or <role>.<cli|model|effort>)", path)
}

func emptyFieldValue(path string) error {
	return envelope.Usage("the value of %q must not be empty (use unset to remove it)", path)
}

// apply sets the field to value on p.
func (f Field) apply(p *Preset, value string) {
	switch {
	case f.top == fieldDescription:
		p.Description = value
	case f.top == fieldExtends:
		p.Extends = value
	default:
		pick := p.Roles[f.role]
		f.set(&pick, value)
		p.Roles[f.role] = pick
	}
}

// clear removes the field from p; a role left with no fields is removed.
func (f Field) clear(p *Preset) {
	switch {
	case f.top == fieldDescription:
		p.Description = ""
	case f.top == fieldExtends:
		p.Extends = ""
	default:
		pick := p.Roles[f.role]
		f.set(&pick, "")
		p.Roles[f.role] = pick
	}
	p.normalize()
}

func (f Field) set(pick *RolePick, value string) {
	switch f.name {
	case FieldCLI:
		pick.CLI = value
	case FieldModel:
		pick.Model = value
	case FieldEffort:
		pick.Effort = value
	}
}
