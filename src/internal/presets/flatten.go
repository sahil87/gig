package presets

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sahil87/gig/internal/roles"
)

// DefaultCLI is the CLI a role gets when no preset (and no flag) names one.
const DefaultCLI = "claude"

// Flat is a preset after `extends` has been resolved: what the resolver reads.
type Flat struct {
	Description string
	Roles       map[string]RolePick
}

// CLIFor returns the CLI the preset gives role: its own entry, else (for a role
// other than session) the worker's, else "" when the preset names none.
func (f Flat) CLIFor(role string) string {
	if cli := f.Roles[role].CLI; cli != "" {
		return cli
	}
	if role != roles.Session {
		return f.Roles[roles.Worker].CLI
	}
	return ""
}

// lookupFunc finds the preset called name in some namespace.
type lookupFunc func(name string) (Preset, bool)

// chainKind tells apart the ways an `extends` chain can be unusable, so a
// write can ignore a dependent's missing parent but not its new cycle.
type chainKind int

const (
	chainMissing chainKind = iota
	chainCycle
	chainTooLong
)

type chainError struct {
	kind chainKind
	msg  string
}

func (e *chainError) Error() string { return e.msg }

// chainOf lists name and its ancestors, child first. It fails when a parent is
// missing, the chain loops, or it is longer than MaxChain presets.
func chainOf(name string, get lookupFunc) ([]string, error) {
	var chain []string
	seen := map[string]bool{}
	for cur := name; ; {
		if seen[cur] {
			return nil, &chainError{chainCycle, fmt.Sprintf("extends cycle: %s", arrow(append(chain, cur)))}
		}
		p, ok := get(cur)
		if !ok {
			return nil, &chainError{chainMissing, fmt.Sprintf("extends unknown preset %q", cur)}
		}
		seen[cur] = true
		chain = append(chain, cur)
		if len(chain) > MaxChain {
			return nil, &chainError{chainTooLong, fmt.Sprintf("extends chain is longer than %d presets: %s", MaxChain, arrow(chain))}
		}
		if p.Extends == "" {
			return chain, nil
		}
		cur = p.Extends
	}
}

func arrow(names []string) string { return strings.Join(names, " -> ") }

// isChainKind reports whether err is a chain failure of the given kind.
func isChainKind(err error, kind chainKind) bool {
	var ce *chainError
	return errors.As(err, &ce) && ce.kind == kind
}

// flatten resolves name through `extends`: child over parent per field, role
// maps merged by key, and the description the child's own.
func flatten(name string, get lookupFunc) (Flat, error) {
	chain, err := chainOf(name, get)
	if err != nil {
		return Flat{}, err
	}
	flat := Flat{Roles: map[string]RolePick{}}
	for i := len(chain) - 1; i >= 0; i-- { // root ancestor first, the child last
		p, _ := get(chain[i])
		for role, pick := range p.Roles {
			flat.Roles[role] = flat.Roles[role].overlay(pick)
		}
	}
	child, _ := get(name)
	flat.Description = child.Description
	return flat, nil
}
