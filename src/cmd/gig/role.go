package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/roles"
)

const nameRule = "letters, digits, _ and -; at most 64 characters, not starting with -"

func roleCmd() *cobra.Command {
	var unused bool
	cmd := &cobra.Command{
		Use:   "role",
		Short: "List, register and remove the roles tools define",
		Long: `List, register and remove roles. gig ships five roles (session, orchestrator,
worker, review, quick) for resolution. A tool can register more here so presets
can assign them and lookups resolve without a warning.

A tool's registrations live in ~/.config/gig/roles.d/<tool>.yaml, one file per
tool, written only by gig role add and rm. A role stays registered until every
tool that registered it has removed it. Shipped role names and gig command names
cannot be registered.

Exit codes: 0 success, 1 refused or not found, 2 usage error.`,
		Example: `  gig role ls
  gig role add triage --by fab --about "sorts incoming work"
  gig role rm triage --by fab`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	// Hidden: lets `gig role bogus --json` report the unknown command instead
	// of an unknown flag.
	cmd.Flags().BoolVar(&unused, "json", false, "")
	_ = cmd.Flags().MarkHidden("json")
	cmd.AddCommand(roleLsCmd(), roleAddCmd(), roleRmCmd())
	return cmd
}

func roleLsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List the shipped and registered roles",
		Long: `List every known role: the shipped roles first, in shipped order, then the
registered ones alphabetically. A role several tools registered is listed once
with all of them in BY; shipped roles are owned by gig. A file that cannot be
read is skipped with a warning.

Exit codes: 0 success, 1 no $HOME, 2 usage error.`,
		Example: `  gig role ls
  gig role ls --json`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := config.Root()
			if err != nil {
				return err
			}
			reg := roles.Load(root)
			list := reg.List()
			return emit(cmd, asJSON, list, reg.Warnings, render.RoleList(list))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a schema-1 JSON envelope")
	return cmd
}

// roleTarget is the role and tool a command names, checked.
type roleTarget struct{ name, by string }

// parseRoleTarget checks the role argument and --by: a malformed or missing
// one is a usage error.
func parseRoleTarget(args []string, by string) (roleTarget, error) {
	name := args[0]
	if !roles.ValidName(name) {
		return roleTarget{}, envelope.Usage("invalid role name %q (%s)", name, nameRule)
	}
	if by == "" {
		return roleTarget{}, envelope.Usage("--by <tool> is required: the tool that registers the role")
	}
	if !roles.ValidName(by) {
		return roleTarget{}, envelope.Usage("invalid tool name %q (%s)", by, nameRule)
	}
	return roleTarget{name, by}, nil
}

// checkAbout refuses an --about that is not one short line.
func checkAbout(about string) error {
	if strings.ContainsAny(about, "\r\n") {
		return envelope.Usage("--about must be one line")
	}
	if n := utf8.RuneCountInString(about); n > roles.MaxAboutLen {
		return envelope.Usage("--about is %d characters; the limit is %d", n, roles.MaxAboutLen)
	}
	return nil
}

func roleAddCmd() *cobra.Command {
	var asJSON bool
	var by, about string
	cmd := &cobra.Command{
		Use:   "add <name> --by <tool> [--about <text>]",
		Short: "Register a role for a tool",
		Long: `Register <name> as a role the tool --by uses, in ~/.config/gig/roles.d/<tool>.yaml.
Only that tool's file is written, atomically. Registering again is fine: a
different --about replaces the stored one, and identical input changes nothing.
Shipped role names and gig command names cannot be registered.
A registered role may be assigned in presets and resolves without a warning;
it takes the worker's CLI settings unless a preset or CLI says otherwise.
--about is one line of at most 256 characters.

Exit codes: 0 success, 1 a shipped role name, a gig command name or no $HOME,
2 usage error (no --by, an invalid name, a bad --about).`,
		Example: `  gig role add triage --by fab
  gig role add hydrate --by fab --about "writes the docs after a change" --json`,
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := parseRoleTarget(args, by)
			if err != nil {
				return err
			}
			if err := checkAbout(about); err != nil {
				return err
			}
			root, err := config.Root()
			if err != nil {
				return err
			}
			if err := roles.Add(root, t.name, t.by, about, reservedCommandNames(cmd.Root())); err != nil {
				return err
			}
			reg := roles.Load(root)
			entry, _ := reg.Entry(t.name)
			human := fmt.Sprintf("registered role %q for %q (%s)\n", t.name, t.by, roles.Path(root, t.by))
			return emit(cmd, asJSON, entry, reg.Warnings, human)
		},
	}
	cmd.Flags().StringVar(&by, "by", "", "the tool registering the role (required)")
	cmd.Flags().StringVar(&about, "about", "", "one line describing the role")
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}

// roleRemoved is the `result` of `gig role rm`.
type roleRemoved struct {
	Name    string `json:"name"`
	By      string `json:"by"`
	Removed bool   `json:"removed"`
}

func roleRmCmd() *cobra.Command {
	var asJSON bool
	var by string
	cmd := &cobra.Command{
		Use:   "rm <name> --by <tool>",
		Short: "Remove a tool's registration of a role",
		Long: `Remove <name> from ~/.config/gig/roles.d/<tool>.yaml, deleting the file when its
last role goes. The role stays known while another tool still registers it.
When it is no longer known and your presets still assign it, gig warns and
names them; presets are never edited.

Exit codes: 0 success, 1 the tool did not register the role, a shipped role
name or no $HOME, 2 usage error (no --by, an invalid name).`,
		Example: `  gig role rm triage --by fab
  gig role rm triage --by fab --json`,
		Args:              usageArgs(cobra.ExactArgs(1)),
		ValidArgsFunction: firstArgCompletion(completeRegisteredRoles),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := parseRoleTarget(args, by)
			if err != nil {
				return err
			}
			root, err := config.Root()
			if err != nil {
				return err
			}
			if err := roles.Remove(root, t.name, t.by); err != nil {
				return err
			}
			reg := roles.Load(root)
			warnings := append([]string{}, reg.Warnings...)
			if w := assignedWarning(root, reg, t.name); w != "" {
				warnings = append(warnings, w)
			}
			human := fmt.Sprintf("removed role %q for %q\n", t.name, t.by)
			return emit(cmd, asJSON, roleRemoved{t.name, t.by, true}, warnings, human)
		},
	}
	cmd.Flags().StringVar(&by, "by", "", "the tool that registered the role (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}

// assignedWarning names the user presets that still assign role once no tool
// registers it; "" when the role is still known or no preset assigns it.
func assignedWarning(root string, reg *roles.Registry, role string) string {
	if reg.Known(role) {
		return ""
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	ps, err := presets.Load(root, cwd)
	if err != nil {
		return ""
	}
	names := ps.UserPresetsAssigning(role)
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("role %q is no longer known; user presets still assign it: %s", role, strings.Join(names, ", "))
}
