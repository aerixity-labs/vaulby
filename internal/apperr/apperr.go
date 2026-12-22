// Package apperr attaches stable machine-readable codes to errors. The macOS
// app matches on these codes, so they are part of the JSON contract.
package apperr

import (
	"context"
	"errors"
)

// Code identifies a class of failure.
type Code string

// Stable error codes. Never rename one: the app depends on them.
const (
	OpMissing             Code = "op_missing"
	TokenInvalid          Code = "token_invalid"
	NotConfigured         Code = "not_configured"
	DestinationUnwritable Code = "destination_unwritable"
	OpFailed              Code = "op_failed"
	AgentFailed           Code = "agent_failed"
	BrewMissing           Code = "brew_missing"
	InvalidInput          Code = "invalid_input"
	Cancelled             Code = "cancelled"
	Internal              Code = "internal"
)

// Error is an error with a code.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Wrap tags err with code. A nil err stays nil.
func Wrap(code Code, err error) error {
	if err == nil {
		return nil
	}

	return &Error{Code: code, Err: err}
}

// New returns a coded error with the given message.
func New(code Code, msg string) error {
	return &Error{Code: code, Err: errors.New(msg)}
}

// CodeOf returns Cancelled when err's chain holds context.Canceled, else the
// outermost code in the chain, or Internal.
func CodeOf(err error) Code {
	if errors.Is(err, context.Canceled) {
		return Cancelled
	}

	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}

	return Internal
}
