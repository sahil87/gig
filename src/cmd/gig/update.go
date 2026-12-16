package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/toolkit"
	"github.com/sahil87/gig/internal/update"
)

func updateCmd() *cobra.Command {
	var skipBrewUpdate bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update the gig binary via shll (or Homebrew fallback)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := update.Run(cmd.Context(), skipBrewUpdate, version, cmd.OutOrStdout(), cmd.ErrOrStderr())
			var exitErr *update.ExitError
			if errors.As(err, &exitErr) {
				return &exitCodeError{code: exitErr.Code}
			}
			// internal/update writes its own single-line hint to errOut for
			// missing shll/brew before returning these sentinels. Return
			// exitCodeError so main exits silently with the typed status (and
			// serve --stdio stays alive) without duplicate error formatting.
			if errors.Is(err, update.ErrShllNotFound) || errors.Is(err, update.ErrBrewNotFound) {
				return &exitCodeError{code: toolkit.ExitGeneralError}
			}
			return err
		},
	}
	// --skip-brew-update is retained as a visible compatibility flag per the
	// toolkit update standard (no-op when delegating to shll; skips internal
	// `brew update` in the standalone Homebrew fallback).
	cmd.Flags().BoolVar(&skipBrewUpdate, "skip-brew-update", false,
		"compatibility flag: no-op when delegating to shll; skips brew update in the Homebrew fallback")
	cmd.Flags().BoolVar(&skipBrewUpdate, "no-brew-update", false,
		"alias for --skip-brew-update")
	return cmd
}
