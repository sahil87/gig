package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/aliases"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/roles"
)

func aliasCmd() *cobra.Command {
	var unused bool
	cmd := &cobra.Command{
		Use:   "alias",
		Short: "List, add and remove the words that expand to a role",
		Long: `List, add and remove the shorthand aliases that expand in the root form
gig <alias>. gig ships quick (fast), research (session) and think (session).
An alias names a role and nothing else; it carries no flags or settings.

Your aliases live in ~/.config/gig/aliases.yaml, written only by gig alias add
and rm. A null value disables a shipped alias. Aliases apply only to gig
<alias>: who, start, run and every JSON envelope still take role names, and
refuse an alias with the role it means.

Exit codes: 0 success, 1 refused or not found, 2 usage error.`,
		Example: `  gig alias ls
  gig alias add plan orchestrator
  gig alias rm think`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	// Hidden: lets `gig alias bogus --json` report the unknown command instead
	// of an unknown flag.
	cmd.Flags().BoolVar(&unused, "json", false, "")
	_ = cmd.Flags().MarkHidden("json")
	cmd.AddCommand(aliasLsCmd(), aliasAddCmd(), aliasRmCmd())
	return cmd
}

// loadAliasSet reads the roles and aliases under root with the reserved names
// from the command tree.
func loadAliasSet(cmd *cobra.Command, root string) (*aliases.Set, *roles.Registry) {
	registry := roles.Load(root)
	return aliasSet(root, registry, reservedCommandNames(cmd.Root())), registry
}

// aliasWarnings lists the role and alias loading warnings for an alias
// command; no other command reports alias warnings.
func aliasWarnings(set *aliases.Set, registry *roles.Registry) []string {
	return append(append([]string{}, registry.Warnings...), set.Warnings...)
}

func aliasLsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List the shipped and user aliases",
		Long: `List every alias sorted by name: the shipped defaults, your entries from
~/.config/gig/aliases.yaml, and shipped aliases you disabled or that a role now
shadows. SOURCE is shipped, user, disabled or shadowed. A user entry that is
ignored is not listed; the warning says why.

Exit codes: 0 success, 1 no $HOME, 2 usage error.`,
		Example: `  gig alias ls
  gig alias ls --json`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := config.Root()
			if err != nil {
				return err
			}
			set, registry := loadAliasSet(cmd, root)
			list := set.List()
			return emit(cmd, asJSON, list, aliasWarnings(set, registry), render.AliasList(list))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a schema-1 JSON envelope")
	return cmd
}

func aliasAddCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "add <alias> <role>",
		Short: "Make a word expand to a role",
		Long: `Make <alias> expand to <role> in gig <alias>, writing ~/.config/gig/aliases.yaml
atomically. Re-adding the same mapping changes nothing. Adding a shipped alias
with its shipped role removes your entry, which re-enables it.

An invalid name is a usage error. A gig command name or a known role cannot be
an alias, and <role> must be a known role.

Exit codes: 0 success, 1 a command or role name, an unknown role or no $HOME,
2 usage error (an invalid name).`,
		Example: `  gig alias add plan orchestrator
  gig alias add quick fast --json`,
		Args: usageArgs(cobra.ExactArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, role := args[0], args[1]
			if !roles.ValidName(name) {
				return envelope.Usage("invalid alias name %q (%s)", name, nameRule)
			}
			if !roles.ValidName(role) {
				return envelope.Usage("invalid role name %q (%s)", role, nameRule)
			}
			root, err := config.Root()
			if err != nil {
				return err
			}
			registry := roles.Load(root)
			reserved := reservedCommandNames(cmd.Root())
			if err := aliases.Add(root, name, role, aliasRoles(registry), reserved); err != nil {
				return err
			}
			set := aliasSet(root, registry, reserved)
			human := fmt.Sprintf("saved alias %q for %q (%s)\n", name, role, aliases.Path(root))
			return emit(cmd, asJSON, set.List(), aliasWarnings(set, registry), human)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}

func aliasRmCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "rm <alias>",
		Short: "Stop a word from expanding",
		Long: `Make <alias> stop expanding. A user alias loses its entry; a shipped alias is
disabled with null, so add it again to re-enable it. The file is deleted when
no entry remains.

Exit codes: 0 success, 1 not an alias or no $HOME, 2 usage error.`,
		Example: `  gig alias rm think
  gig alias rm plan --json`,
		Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			root, err := config.Root()
			if err != nil {
				return err
			}
			registry := roles.Load(root)
			reserved := reservedCommandNames(cmd.Root())
			if err := aliases.Remove(root, name, aliasRoles(registry), reserved); err != nil {
				return err
			}
			set := aliasSet(root, registry, reserved)
			human := fmt.Sprintf("removed alias %q\n", name)
			return emit(cmd, asJSON, set.List(), aliasWarnings(set, registry), human)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}
