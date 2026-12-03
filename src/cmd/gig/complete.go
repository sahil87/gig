package main

import (
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/models"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/roles"
)

type completionFunc = func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective)

// completeNames offers the names that start with prefix. It skips an empty
// name and one with whitespace anywhere: Cobra ends a candidate at a tab or
// newline and trims it, and the generated Bash script splits it at a space,
// so accepting such a candidate would insert a different string.
func completeNames(names []string, prefix string) ([]string, cobra.ShellCompDirective) {
	var matches []string
	for _, name := range names {
		if name != "" && strings.HasPrefix(name, prefix) && !strings.ContainsFunc(name, unicode.IsSpace) {
			matches = append(matches, name)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}

func firstArgCompletion(complete completionFunc) completionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return cobra.NoFileCompletions(cmd, args, prefix)
		}
		return complete(cmd, args, prefix)
	}
}

// completionRoleNames returns the registry order, including shipped roles.
func completionRoleNames() []string {
	root, err := config.Root()
	if err != nil {
		return nil
	}
	entries := roles.Load(root).List()
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names
}

func completeShorthandRoles(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	reserved := reservedCommandNames(cmd.Root())
	names := slices.DeleteFunc(completionRoleNames(), func(name string) bool {
		_, reserved := reserved[name]
		return reserved
	})
	return completeNames(names, prefix)
}

func completeRoles(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return completeNames(completionRoleNames(), prefix)
}

func completeAgentArgs(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveDefault
}

// literalPositionals restores the words after a real "--". Cobra checks for
// flag values before parsing the delimiter and can strip the last positional
// or split the prefix during that check.
func literalPositionals(complete completionFunc, words []string) completionFunc {
	positionals, prefix := words[:len(words)-1], words[len(words)-1]
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		beforeDash := slices.Clone(args[:cmd.ArgsLenAtDash()])
		return complete(cmd, append(beforeDash, positionals...), prefix)
	}
}

func loadCompletionPresets() (*presets.Set, error) {
	root, err := config.Root()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return presets.Load(root, cwd)
}

func completePresets(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	set, err := loadCompletionPresets()
	if err != nil {
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
	return completeNames(set.Names(), prefix)
}

func completeUserPresets(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	set, err := loadCompletionPresets()
	if err != nil {
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
	var names []string
	for _, entry := range set.List() {
		if entry.Source == presets.SourceUser {
			names = append(names, entry.Name)
		}
	}
	return completeNames(names, prefix)
}

func completePresetField(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		return completeUserPresets(cmd, args, prefix)
	case 1:
		if names := completionRoleNames(); names != nil {
			return completeNames(presets.FieldPaths(names), prefix)
		}
	}
	return cobra.NoFileCompletions(cmd, args, prefix)
}

func completeCLIs(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	defs, err := loadDefinitions()
	if err != nil {
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
	return completeNames(defs.Names(), prefix)
}

func completeModels(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return completeCLIOptions(cmd, prefix, func(def *clis.Definition) []string {
		var ids []string
		for _, row := range models.Known(def) {
			ids = append(ids, row.ID)
		}
		return ids
	})
}

func completeEfforts(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return completeCLIOptions(cmd, prefix, func(def *clis.Definition) []string {
		return def.Can.Effort
	})
}

// completeCLIOptions uses the parsed CLI override when present. With no
// override it visits CLIs in name order, keeping the first of each option.
func completeCLIOptions(cmd *cobra.Command, prefix string, options func(*clis.Definition) []string) ([]string, cobra.ShellCompDirective) {
	defs, err := loadDefinitions()
	if err != nil {
		return cobra.NoFileCompletions(cmd, nil, prefix)
	}
	cli, _ := cmd.Flags().GetString(cliFlag)
	if cli != "" {
		def, err := defs.Lookup(cli)
		if err != nil {
			return cobra.NoFileCompletions(cmd, nil, prefix)
		}
		return completeNames(options(def), prefix)
	}
	var names []string
	seen := map[string]bool{}
	for _, def := range defs.List() {
		for _, option := range options(def) {
			if !seen[option] {
				names = append(names, option)
				seen[option] = true
			}
		}
	}
	return completeNames(names, prefix)
}

func completeHooks(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	root, err := config.Root()
	if err != nil {
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
	var names []string
	for _, hook := range hooks.Load(root).Hooks {
		names = append(names, hook.Name)
	}
	return completeNames(names, prefix)
}

func completeRegisteredRoles(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	root, err := config.Root()
	if err != nil {
		return cobra.NoFileCompletions(cmd, args, prefix)
	}
	return completeNames(roles.Load(root).RegisteredNames(), prefix)
}
