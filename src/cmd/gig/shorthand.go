package main

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/aliases"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/roles"
)

func reservedCommandNames(root *cobra.Command) map[string]struct{} {
	// Cobra normally installs these commands during Execute, after the rewrite.
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	// Cobra only keeps the hidden completion command when it is invoked.
	names := map[string]struct{}{
		cobra.ShellCompRequestCmd:       {},
		cobra.ShellCompNoDescRequestCmd: {},
	}
	for _, cmd := range root.Commands() {
		names[cmd.Name()] = struct{}{}
		for _, alias := range cmd.Aliases {
			names[alias] = struct{}{}
		}
	}
	return names
}

// rewriteRoleArgs expands a known role or an effective alias to start and
// returns the registry it checked. An empty registry still knows the shipped
// roles, and the shipped aliases apply even without a config root.
func rewriteRoleArgs(root *cobra.Command, args []string, startName string) ([]string, *roles.Registry) {
	registry := &roles.Registry{}
	reserved := reservedCommandNames(root)

	searchArgs := args
	offset := 0
	completing := len(args) > 0 && isCompletionRequest(args[0])
	if completing {
		if len(args) < 3 {
			return args, registry
		}
		// The last word is still being typed.
		searchArgs = args[1 : len(args)-1]
		offset = 1
	}

	// Match Cobra's completion-command search before Execute installs the real command.
	completionRequest := &cobra.Command{
		Use:     cobra.ShellCompRequestCmd,
		Aliases: []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:  true,
		Args:    cobra.ArbitraryArgs,
	}
	root.AddCommand(completionRequest)
	index, name := -1, ""
	if found, _, _ := root.Find(searchArgs); found == root {
		index, name = firstPositional(searchArgs)
	}
	root.RemoveCommand(completionRequest)

	if index < 0 {
		return args, registry
	}
	if _, isReserved := reserved[name]; isReserved {
		return args, registry
	}
	configRoot := ""
	if root, err := config.Root(); err == nil {
		configRoot = root
		registry = roles.Load(configRoot)
	}
	// Precedence is command > known role > alias. An alias expands only when
	// the word is neither a command nor a known role.
	target := ""
	if registry.Known(name) {
		target = name
	} else if role, ok := aliasSet(configRoot, registry, reserved).Lookup(name); ok {
		target = role
	}
	if target == "" {
		if completing {
			// Let root completion decline the unknown word even if it is
			// followed by flags that the root does not accept.
			root.DisableFlagParsing = true
		}
		return args, registry
	}
	rewritten := slices.Clone(args)
	rewritten[offset+index] = target
	// Put start before any flags so Cobra passes them all to start.
	if completing {
		return append([]string{args[0], startName}, rewritten[1:]...), registry
	}
	return append([]string{startName}, rewritten...), registry
}

// aliasSet loads the user's aliases over the shipped defaults. Callers that
// only need the shipped defaults pass an empty root.
func aliasSet(root string, registry *roles.Registry, reserved map[string]struct{}) *aliases.Set {
	return aliases.Load(root, aliasRoles(registry), reserved)
}

// aliasRoles describes the known roles to the alias package: membership plus
// the order a "not a known role" diagnostic lists them in.
func aliasRoles(registry *roles.Registry) aliases.Roles {
	return aliases.Roles{
		Known: registry.Known,
		Names: append(append([]string{}, roles.Shipped...), registry.RegisteredNames()...),
	}
}

func isCompletionRequest(arg string) bool {
	return arg == cobra.ShellCompRequestCmd || arg == cobra.ShellCompNoDescRequestCmd
}
