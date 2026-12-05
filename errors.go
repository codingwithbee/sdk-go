package bee

import (
	"fmt"
	"strings"
)

// APIError is returned when the Bee HTTP API answers with an error, or when an
// API response cannot be decoded.
//
// Status is the HTTP status code (zero for transport or decoding failures),
// Code is the stable machine-readable error code and Message is the
// human-readable explanation.
type APIError struct {
	// Status is the HTTP status code, or zero when no response was received.
	Status int
	// Code is the backend error code, for example "workspace_not_found".
	Code string
	// Message is the human-readable error message.
	Message string
	// Details is optional structured error context.
	Details any
	// Cause is the underlying network or decoding error, when any.
	Cause error
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e == nil {
		return "bee: api error"
	}
	var b strings.Builder
	b.WriteString("bee: api error")
	if e.Status != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.Status)
	}
	if e.Code != "" {
		fmt.Fprintf(&b, " %s", e.Code)
	}
	if e.Message != "" {
		fmt.Fprintf(&b, ": %s", e.Message)
	}
	return b.String()
}

// Unwrap exposes the underlying transport or decoding error so callers can use
// errors.Is and errors.As.
func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// CLIError is returned when the selected CLI command cannot be started, exits
// unsuccessfully, or emits an error event.
//
// ExitCode is the process exit status, or -1 when the command was not started
// (for example because an SDK-side argument was invalid).
type CLIError struct {
	// Command is the executable that was invoked.
	Command string
	// ExitCode is the process exit code, or -1 when the command was not run.
	ExitCode int
	// Message is the extracted error text.
	Message string
	// Stderr is the captured standard error output, when available.
	Stderr string
	// Cause is the underlying process start or context error, when any.
	Cause error
}

// Error implements the error interface.
func (e *CLIError) Error() string {
	if e == nil {
		return "bee: cli error"
	}
	var b strings.Builder
	b.WriteString("bee: cli error")
	if e.Command != "" {
		fmt.Fprintf(&b, " (%s", e.Command)
		if e.ExitCode >= 0 {
			fmt.Fprintf(&b, ", exit %d", e.ExitCode)
		}
		b.WriteString(")")
	}
	if e.Message != "" {
		fmt.Fprintf(&b, ": %s", e.Message)
	}
	return b.String()
}

// Unwrap exposes the underlying process error so callers can use errors.Is.
func (e *CLIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
