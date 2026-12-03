package main

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
	"github.com/sahil87/gig/internal/suggest"
)

const lookupRoleHelp = `A near miss of a known role is a usage error (exit 2) with a "did you mean"
suggestion. One edit qualifies, or two if the typed name has at least six
characters. An adjacent swap counts as one edit. Other unknown roles resolve
as a worker with a warning.`

// lookupRequest is what `who`, `start` and `run` share: the one-launch
// overrides, --json, and the optional role they all resolve the same way.
type lookupRequest struct {
	flags  resolve.Flags
	asJSON bool
}

// addFlags registers the four override flags with shorthands and completion,
// and adds --json.
// scope names what the overrides apply to ("lookup" or "launch"). jsonUsage
// is the command's own description of --json.
func (r *lookupRequest) addFlags(cmd *cobra.Command, scope, jsonUsage string) {
	cmd.Flags().StringVarP(&r.flags.CLI, "cli", "c", "", "use this agent CLI for this "+scope+" (not saved)")
	cmd.Flags().StringVarP(&r.flags.Model, "model", "m", "", "use this model for this "+scope+" (not saved)")
	cmd.Flags().StringVarP(&r.flags.Effort, "effort", "e", "", "use this effort level for this "+scope+" (not saved)")
	cmd.Flags().StringVarP(&r.flags.Preset, "preset", "p", "", "use this preset for this "+scope+" (not saved)")
	cmd.Flags().BoolVar(&r.asJSON, "json", false, jsonUsage)
	for name, complete := range map[string]completionFunc{
		"cli": completeCLIs, "model": completeModels, "effort": completeEfforts, "preset": completePresets,
	} {
		if err := cmd.RegisterFlagCompletionFunc(name, complete); err != nil {
			panic(err) // these flags are defined and registered together
		}
	}
}

// normalizeEmptyShortValues expands -x= to --name= for a value-taking flag.
// pflag otherwise parses the short form's value as a literal equals sign.
func normalizeEmptyShortValues(root *cobra.Command, args []string) []string {
	if !slices.ContainsFunc(args, func(arg string) bool {
		return len(arg) == 3 && arg[0] == '-' && arg[1] != '-' && arg[2] == '='
	}) {
		return args
	}
	cmd, commandArgs, err := root.Find(args)
	if err != nil || cmd == root || cmd.DisableFlagParsing {
		return args
	}
	// Scan the arguments Cobra will parse, with the command name removed.
	cmd.InitDefaultHelpFlag()
	flags := cmd.Flags()
	var normalized []string
	for i := 0; i < len(commandArgs); i++ {
		arg := commandArgs[i]
		if arg == "--" {
			break
		}
		if name, long := strings.CutPrefix(arg, "--"); long {
			if flag := flags.Lookup(name); flag != nil && flag.NoOptDefVal == "" {
				i++
			}
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		// A value-taking shorthand ends the cluster and may consume the next token.
		for j := 1; j < len(arg); j++ {
			flag := flags.ShorthandLookup(arg[j : j+1])
			if flag == nil {
				break
			}
			rest := arg[j+1:]
			if flag.NoOptDefVal == "" {
				if rest == "" {
					i++
				} else if j == 1 && rest == "=" {
					if normalized == nil {
						normalized = slices.Clone(commandArgs)
					}
					normalized[i] = "--" + flag.Name + "="
				}
				break
			}
			if strings.HasPrefix(rest, "=") {
				break
			}
		}
	}
	if normalized == nil {
		return args
	}
	return append(strings.Fields(cmd.CommandPath())[1:], normalized...)
}

// roleOf is the role named by the optional positional argument: session when
// there is none; an invalid name is a usage error.
func roleOf(positional []string) (string, error) {
	role := roles.Session
	if len(positional) == 1 {
		role = positional[0]
	}
	if !roles.ValidName(role) {
		return "", envelope.Usage("invalid role name %q (%s)", role, nameRule)
	}
	return role, nil
}

// loadedLookup holds the context and hook registrations shared by every
// role resolved in one invocation.
type loadedLookup struct {
	*lookupContext
	deps            resolve.Deps
	loadingWarnings []string
}

func loadLookup() (*loadedLookup, error) {
	ctx, err := loadContext()
	if err != nil {
		return nil, err
	}
	hookSet := hooks.Load(ctx.root)
	return &loadedLookup{
		lookupContext:   ctx,
		deps:            resolve.Deps{Known: ctx.roles.Known, Hooks: hookSet},
		loadingWarnings: append(ctx.warnings(), hookSet.Warnings...),
	}, nil
}

func (l *loadedLookup) resolve(role string, flags resolve.Flags) (*resolve.Outcome, error) {
	return resolve.Resolve(role, flags, l.defs, l.presets, l.cwd, l.deps)
}

// resolve runs the lookup for role. Warnings (skipped files, unknown role,
// ignored flags) go to stderr, also when the lookup fails, since they may say
// why; they are returned too, for output that carries them.
func (r *lookupRequest) resolve(cmd *cobra.Command, role string) (*resolve.Outcome, []string, error) {
	lookup, err := loadLookup()
	if err != nil {
		return nil, nil, err
	}
	if !lookup.roles.Known(role) {
		if name, ok := suggest.Nearest(role, roleSuggestionCandidates(lookup.roles)); ok {
			printWarnings(cmd, lookup.loadingWarnings)
			return nil, nil, envelope.Usage("unknown role %q%s", role, suggest.Clause(name))
		}
	}
	out, err := lookup.resolve(role, r.flags)
	if err != nil {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, err
	}
	warnings := append(lookup.loadingWarnings, out.Warnings...)
	printWarnings(cmd, warnings)
	return out, warnings, nil
}

// roleSuggestionCandidates gives shipped roles priority on a tie and sorts
// each group alphabetically without changing the roster's display order.
func roleSuggestionCandidates(registry *roles.Registry) []string {
	shipped := slices.Clone(roles.Shipped)
	slices.Sort(shipped)
	return append(shipped, registry.RegisteredNames()...)
}

// launchArgs splits a command line at --. Before it, start accepts a role
// and run also accepts a prompt. Everything after -- goes to the agent.
func launchArgs(cmd *cobra.Command, args []string, maxPositional int) (role string, prompt *string, extra []string, err error) {
	positional := args
	if dash := cmd.ArgsLenAtDash(); dash >= 0 {
		positional, extra = args[:dash], args[dash:]
	}
	if len(positional) > maxPositional {
		return "", nil, nil, envelope.Usage("accepts at most %d arg(s) before --, received %d", maxPositional, len(positional))
	}
	if len(positional) == 2 {
		prompt = &positional[1]
		positional = positional[:1]
	}
	role, err = roleOf(positional)
	return role, prompt, extra, err
}
