// Package envelope builds the versioned JSON every `--json` output uses, and
// the typed error that tells main which exit code a failure maps to.
package envelope

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sahil87/gig/internal/toolkit"
)

// Schema is the envelope version. Later steps add fields and layers as
// optional; they never reshape what is here.
const Schema = 1

// Error codes in the error envelope.
const (
	CodeUsage       = "usage"
	CodeOperational = "operational"
)

type success struct {
	Schema   int      `json:"schema"`
	Result   any      `json:"result"`
	Sources  any      `json:"sources,omitempty"`
	Warnings []string `json:"warnings"`
}

type failure struct {
	Schema int       `json:"schema"`
	Error  errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

// Success renders one success envelope. sources may be nil (list commands
// omit it); warnings is always rendered as an array.
func Success(result, sources any, warnings []string) ([]byte, error) {
	if warnings == nil {
		warnings = []string{}
	}
	return marshal(success{Schema, result, sources, warnings})
}

// Failure renders one error envelope. An empty field is omitted.
func Failure(code, message, field string) []byte {
	out, _ := marshal(failure{Schema, errorBody{code, message, field}}) // plain strings cannot fail to encode
	return out
}

func marshal(v any) ([]byte, error) {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// Error is a failure that knows whether it is a usage or an operational error.
type Error struct {
	Code    string
	Message string
	Field   string
}

func (e *Error) Error() string { return e.Message }

// Usage builds a usage error (exit 2).
func Usage(format string, args ...any) error {
	return &Error{Code: CodeUsage, Message: fmt.Sprintf(format, args...)}
}

// FieldError builds an error that identifies the refused field.
func FieldError(code, field, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Field: field}
}

// Classify returns the error code and exit status for err. An error that is
// not an *Error is operational (exit 1).
func Classify(err error) (code string, exit int) {
	var e *Error
	if errors.As(err, &e) && e.Code == CodeUsage {
		return CodeUsage, toolkit.ExitInvalidArgs
	}
	return CodeOperational, toolkit.ExitGeneralError
}
