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
func rewriteRoleArgs(root *cobra.Command, args []string) ([]string, *roles.Registry) {
	registry := &roles.Registry{}
	name := firstPositionalArg(args)
	if name == "" {
		return args, registry
	}
	if _, reserved := reservedCommandNames(root)[name]; reserved {
		return args, registry
	}
	if configRoot, err := config.Root(); err == nil {
		registry = roles.Load(configRoot)
	}
	if registry.Known(name) {
		// Put start before any flags so Cobra passes them all to start.
		args = append([]string{"start"}, args...)
	}
	return args, registry
}
