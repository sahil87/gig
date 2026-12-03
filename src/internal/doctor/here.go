package doctor

import (
	"fmt"

	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/resolve"
)

type Here struct {
	Role    string       `json:"role"`
	Preset  string       `json:"preset"`
	Sources []HereSource `json:"sources"`
}

type HereSource struct {
	Source  string `json:"source"`
	Name    string `json:"name,omitempty"`
	Outcome string `json:"outcome"`
	Used    bool   `json:"used"`

	Detail string `json:"-"` // optional hook source text for the human label
}

func buildHere(session *resolve.Outcome, ps *presets.Set, registered []hooks.Hook) *Here {
	if session == nil {
		return nil
	}
	d := session.Decision
	here := &Here{Role: d.Role, Preset: d.Preset}
	records := make(map[string]hooks.Record, len(session.Hooks))
	for _, r := range session.Hooks {
		records[r.Hook] = r
	}
	for _, h := range registered {
		record := records[h.Name]
		here.Sources = append(here.Sources, HereSource{
			Source: resolve.OriginHook, Name: h.Name, Outcome: hookOutcome(record),
			Used: d.Origin.Preset == resolve.OriginHook && d.Origin.PresetHook == h.Name, Detail: record.Source,
		})
	}
	repoOutcome := presetOutcome(ps, ps.Repo.Preset)
	if ps.Repo.Path == "" {
		repoOutcome = "none found"
	}
	here.Sources = append(here.Sources,
		HereSource{Source: resolve.OriginConfig, Outcome: presetOutcome(ps, ps.Machine.Preset), Used: d.Origin.Preset == resolve.OriginConfig},
		HereSource{Source: resolve.OriginRepo, Outcome: repoOutcome, Used: d.Origin.Preset == resolve.OriginRepo},
		HereSource{Source: resolve.OriginBuiltin, Outcome: named(presets.Default), Used: d.Origin.Preset == resolve.OriginBuiltin},
	)
	return here
}

func hookOutcome(record hooks.Record) string {
	switch record.Kind {
	case hooks.RecordNamed:
		return named(record.Preset)
	case hooks.RecordUndefined:
		return named(record.Preset) + " (not defined)"
	case hooks.RecordSilent:
		return "nothing to say"
	case hooks.RecordTimedOut:
		return "timed out"
	case hooks.RecordFailed:
		return "failed: " + record.Reason
	default:
		return "not asked"
	}
}

func presetOutcome(ps *presets.Set, preset string) string {
	if preset == "" {
		return "names no preset"
	}
	if _, ok := ps.Lookup(preset); !ok {
		return named(preset) + " (not defined)"
	}
	return named(preset)
}

func named(preset string) string { return fmt.Sprintf("named %q", preset) }
