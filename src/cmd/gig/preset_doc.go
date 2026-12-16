package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/models"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
)

type appliedPick struct {
	CLI    string `json:"cli"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type presetListEntry struct {
	presets.Listing
	Session *appliedPick `json:"session"`
}

func presetListEntries(ctx *lookupContext, listings []presets.Listing) []presetListEntry {
	out := make([]presetListEntry, len(listings))
	deps := resolve.Deps{Known: ctx.roles.Known}
	for i, item := range listings {
		entry := presetListEntry{Listing: item}
		if res, err := resolve.Resolve(roles.Session, resolve.Flags{Preset: item.Name}, ctx.defs, ctx.presets, ctx.cwd, deps); err == nil {
			d := res.Decision
			entry.Session = &appliedPick{CLI: d.CLI, Model: d.Model, Effort: d.Effort}
		}
		out[i] = entry
	}
	return out
}

type roleOptions struct {
	Efforts []string `json:"efforts"`
}

type presetDocument struct {
	presets.View
	Editable bool                   `json:"editable"`
	Applies  map[string]appliedPick `json:"applies"`
	Options  map[string]roleOptions `json:"options"`
}

func emitPresetDocument(cmd *cobra.Command, ctx *lookupContext, view presets.View, warnings []string) error {
	doc := presetDocument{
		View:     view,
		Editable: view.Source == presets.SourceUser,
		Applies:  make(map[string]appliedPick),
		Options:  make(map[string]roleOptions),
	}
	lookup := loadedLookup{
		lookupContext: ctx,
		deps:          resolve.Deps{Known: ctx.roles.Known},
	}
	for role := range lookup.roster(resolve.Flags{Preset: view.Name}) {
		if role.Err != nil {
			warnings = append(warnings, fmt.Sprintf("role %q: %v", role.Name, role.Err))
			continue
		}
		d := role.Outcome.Decision
		doc.Applies[role.Name] = appliedPick{CLI: d.CLI, Model: d.Model, Effort: d.Effort}
		def, _ := ctx.defs.Lookup(d.CLI) // successful resolution found this definition
		doc.Options[role.Name] = roleOptions{Efforts: presetEffortOptions(def, d.Model)}
		warnings = append(warnings, role.Outcome.Warnings...)
	}
	return emit(cmd, true, doc, uniqueWarnings(warnings), "")
}

func presetEffortOptions(def *clis.Definition, model string) []string {
	if len(def.Can.Effort) == 0 {
		return []string{}
	}
	var modelEfforts []string
	if model != "" {
		modelEfforts = models.KnownEfforts(def, model)
	}
	return presets.EffortOffers(def, modelEfforts)
}
