package clis

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MaxChain is the longest `extends` chain allowed, counting the definition
// itself and every ancestor.
const MaxChain = 5

// entry is a raw definition plus where it came from.
type entry struct {
	raw    raw
	source string
	path   string
}

// flatten resolves name through `extends` against the merged set: child over
// parent per field; roles merge per role and per field; env merges by key; can
// merges per field; lists (start, run, can.effort) are replaced whole.
func flatten(name string, entries map[string]*entry) (*Definition, error) {
	chain, err := chainOf(name, entries)
	if err != nil {
		return nil, err
	}
	d := &Definition{
		Name:   name,
		Source: entries[name].source,
		Path:   entries[name].path,
		Roles:  map[string]RoleEntry{},
		Env:    map[string]string{},
	}
	var can rawCan
	for i := len(chain) - 1; i >= 0; i-- { // root ancestor first, the child last
		overlay(d, &can, chain[i].raw)
	}
	d.Extends = entries[name].raw.Extends
	if d.Prompt == "" {
		d.Prompt = PromptStdin
	}
	if len(d.Start) == 0 {
		return nil, errors.New("start is required and must not be empty")
	}
	d.Can = Can{Effort: can.Effort, Resume: deref(can.Resume, false), Native: deref(can.Native, false)}
	// Without a headless form there is nothing to run, whatever the file says.
	d.Can.Run = len(d.Run) > 0 && deref(can.Run, true)
	d.Process = processDefaults(d.Process)
	return d, nil
}

// processDefaults fills the comm and version defaults on a private copy, so
// the raw definition shared by `extends` children is never changed.
func processDefaults(p *Process) *Process {
	if p == nil {
		return nil
	}
	out := *p
	out.Comm = slices.Clone(p.Comm)
	out.Version = slices.Clone(p.Version)
	if len(out.Comm) == 0 {
		out.Comm = []string{out.Binary}
	}
	if len(out.Version) == 0 {
		out.Version = []string{out.Binary, "--version"}
	}
	return &out
}

func deref(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// chainOf lists name and its ancestors, child first.
func chainOf(name string, entries map[string]*entry) ([]*entry, error) {
	var chain []*entry
	var trail []string
	seen := map[string]bool{}
	for cur := name; ; {
		if seen[cur] {
			return nil, fmt.Errorf("extends cycle: %s", strings.Join(append(trail, cur), " -> "))
		}
		e, ok := entries[cur]
		if !ok {
			return nil, fmt.Errorf("extends unknown CLI %q", cur)
		}
		seen[cur] = true
		trail = append(trail, cur)
		chain = append(chain, e)
		if len(chain) > MaxChain {
			return nil, fmt.Errorf("extends chain is longer than %d definitions: %s", MaxChain, strings.Join(trail, " -> "))
		}
		if e.raw.Extends == "" {
			return chain, nil
		}
		cur = e.raw.Extends
	}
}

// overlay applies one definition's fields over what its parents set.
func overlay(d *Definition, can *rawCan, r raw) {
	if r.Description != "" {
		d.Description = r.Description
	}
	// Lists share one rule: absent (nil) inherits, present, even empty, replaces.
	if r.Start != nil {
		d.Start = r.Start
	}
	if r.Run != nil {
		d.Run = r.Run
	}
	if r.Prompt != "" {
		d.Prompt = r.Prompt
	}
	if r.SkillPrefix != "" {
		d.SkillPrefix = r.SkillPrefix
	}
	if r.Discover != nil { // absent inherits; present, even `{}`, replaces whole
		d.Discover = nil
		if r.Discover.Configured() {
			d.Discover = r.Discover
		}
	}
	if r.Process != nil { // absent inherits; present replaces whole
		d.Process = &Process{Binary: r.Process.Binary, Comm: r.Process.Comm, Version: r.Process.Version}
		if r.Process.Host != nil {
			d.Process.Host = *r.Process.Host
		}
	}
	if r.Skills != nil { // absent inherits; present replaces whole
		d.Skills = r.Skills
	}
	if r.Screen != nil { // absent inherits; present replaces whole
		d.Screen = r.Screen
	}
	if r.Verified != "" { // absent inherits; non-empty replaces
		d.Verified = r.Verified
	}
	for role, e := range r.Roles {
		cur := d.Roles[role]
		if e.Model != "" {
			cur.Model = e.Model
		}
		if e.Effort != "" {
			cur.Effort = e.Effort
		}
		d.Roles[role] = cur
	}
	for k, v := range r.Env {
		d.Env[k] = v
	}
	if r.Can.Run != nil {
		can.Run = r.Can.Run
	}
	if r.Can.Effort != nil {
		can.Effort = r.Can.Effort
	}
	if r.Can.Resume != nil {
		can.Resume = r.Can.Resume
	}
	if r.Can.Native != nil {
		can.Native = r.Can.Native
	}
}
