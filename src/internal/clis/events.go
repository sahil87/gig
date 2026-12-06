package clis

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The built-in installers an `events.installer.reader` may name.
const (
	InstallerNestedJSON     = "nested-json"
	InstallerNamedJSON      = "named-json"
	InstallerHookFile       = "hook-file"
	InstallerTOMLBlock      = "toml-block"
	InstallerOpenCodePlugin = "opencode-plugin"
)

// Installers lists the known installers, in the order error messages name them.
var Installers = []string{
	InstallerNestedJSON, InstallerNamedJSON, InstallerHookFile,
	InstallerTOMLBlock, InstallerOpenCodePlugin,
}

// checkRawEvents validates one file's events block on its own. Installer and
// path may be inherited, so they are checked after flatten (checkEvents).
func checkRawEvents(e *rawEvents) error {
	if e == nil {
		return nil
	}
	if e.Installer == nil && e.Path == "" && e.Moments == nil && e.Payload == nil && e.Reply == "" && e.Note == "" {
		return errors.New("events must set at least one key")
	}
	if e.Installer != nil {
		if e.Installer.Reader == "" {
			return errors.New("events.installer.reader is required")
		}
		if !slices.Contains(Installers, e.Installer.Reader) {
			return fmt.Errorf("events.installer.reader %q is not a known installer (known: %s)", e.Installer.Reader, strings.Join(Installers, ", "))
		}
	}
	if e.Path != "" && !validSkillDir(e.Path) {
		return fmt.Errorf("events.path %q must be ~, a ~/ or / path, or ${NAME:-default} with a ~/-, /- or ~-default", e.Path)
	}
	if e.Moments != nil {
		if err := checkMoments(e.Moments); err != nil {
			return err
		}
	}
	return nil
}

func checkMoments(moments map[string][]EventHook) error {
	if len(moments) == 0 {
		return errors.New("events.moments must name at least one moment")
	}
	for moment, hooks := range moments {
		if !slices.Contains(Moments, moment) {
			return fmt.Errorf("events.moments: %q is not a known moment (known: %s)", moment, strings.Join(Moments, ", "))
		}
		if len(hooks) == 0 {
			return fmt.Errorf("events.moments.%s must not be empty", moment)
		}
		for i, h := range hooks {
			if h.Event == "" {
				return fmt.Errorf("events.moments.%s[%d].event is required", moment, i)
			}
		}
	}
	return nil
}

// checkEvents validates the merged events block: installer and path are
// required once any events key is set.
func checkEvents(e *Events) error {
	if e == nil {
		return nil
	}
	if e.Installer == nil {
		return errors.New("events.installer is required")
	}
	if !slices.Contains(Installers, e.Installer.Reader) {
		return fmt.Errorf("events.installer.reader %q is not a known installer (known: %s)", e.Installer.Reader, strings.Join(Installers, ", "))
	}
	if e.Path == "" {
		return errors.New("events.path is required")
	}
	return checkMoments(e.Moments)
}

// events converts the raw events into the merged definition's Events; every
// present sub-key is carried over so flatten's overlay can merge per key.
func (e *rawEvents) events() *Events {
	if e == nil {
		return nil
	}
	out := &Events{Installer: e.Installer, Path: e.Path, Moments: map[string][]EventHook{}, Reply: e.Reply, Note: e.Note}
	for moment, hooks := range e.Moments {
		out.Moments[moment] = hooks
	}
	if e.Payload != nil {
		out.Payload = &EventPayload{ChatField: e.Payload.ChatField, MidTurnSources: e.Payload.MidTurnSources, IdleField: e.Payload.IdleField}
	}
	return out
}

// overlayEvents merges one definition's events over what its parents set:
// wholesale keys are child-wins when present, moments merge per moment, payload
// merges per field.
func overlayEvents(d *Definition, e *rawEvents) {
	if e == nil {
		return
	}
	if d.Events == nil {
		d.Events = &Events{Moments: map[string][]EventHook{}}
	}
	if e.Installer != nil {
		d.Events.Installer = e.Installer
	}
	if e.Path != "" {
		d.Events.Path = e.Path
	}
	if e.Reply != "" {
		d.Events.Reply = e.Reply
	}
	if e.Note != "" {
		d.Events.Note = e.Note
	}
	for moment, hooks := range e.Moments {
		d.Events.Moments[moment] = hooks
	}
	if e.Payload != nil {
		if d.Events.Payload == nil {
			d.Events.Payload = &EventPayload{}
		}
		if e.Payload.ChatField != "" {
			d.Events.Payload.ChatField = e.Payload.ChatField
		}
		if e.Payload.MidTurnSources != nil {
			d.Events.Payload.MidTurnSources = e.Payload.MidTurnSources
		}
		if e.Payload.IdleField != "" {
			d.Events.Payload.IdleField = e.Payload.IdleField
		}
	}
}

// SortedMoments returns the definition's moments in vocabulary order.
func (d *Definition) SortedMoments() []string {
	if d.Events == nil {
		return nil
	}
	var out []string
	for _, m := range Moments {
		if len(d.Events.Moments[m]) > 0 {
			out = append(out, m)
		}
	}
	return out
}

// HasEvents reports whether the definition carries an events block.
func (d *Definition) HasEvents() bool { return d.Events != nil }
