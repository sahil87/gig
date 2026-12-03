package main

import (
	"github.com/spf13/cobra"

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

// rewriteRoleArgs expands a known role to start and returns the registry it
// checked. An empty registry still knows the shipped roles.
func rewriteRoleArgs(root *cobra.Command, args []string, startName string) ([]string, *roles.Registry) {
	registry := &roles.Registry{}
	reserved := reservedCommandNames(root)

	searchArgs := args
	completing := len(args) > 0 && isCompletionRequest(args[0])
	if completing {
		if len(args) < 3 {
			return args, registry
		}
		// The last word is still being typed.
		searchArgs = args[1 : len(args)-1]
	}

	// Match Cobra's completion-command search before Execute installs the real command.
	completionRequest := &cobra.Command{
		Use:     cobra.ShellCompRequestCmd,
		Aliases: []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:  true,
		Args:    cobra.ArbitraryArgs,
	}
	root.AddCommand(completionRequest)
	name := unknownCommand(root, searchArgs)
	root.RemoveCommand(completionRequest)

	if name == "" {
		return args, registry
	}
	if _, isReserved := reserved[name]; isReserved {
		return args, registry
	}
	if configRoot, err := config.Root(); err == nil {
		registry = roles.Load(configRoot)
	}
	if registry.Known(name) {
		// Put start before any flags so Cobra passes them all to start.
		if completing {
			return append([]string{args[0], startName}, args[1:]...), registry
		}
		args = append([]string{startName}, args...)
	} else if completing {
		// Let root completion decline the unknown word even if it is
		// followed by flags that the root does not accept.
		root.DisableFlagParsing = true
	}
	return args, registry
}

func isCompletionRequest(arg string) bool {
	return arg == cobra.ShellCompRequestCmd || arg == cobra.ShellCompNoDescRequestCmd
}
