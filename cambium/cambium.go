// Package cambium is middleware for command lines. It works like the middleware
// of net/http: a Handler runs a command, and a Middleware wraps a Handler.
//
// It is named after the layer that joins the root and the top of a graft.
package cambium

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
)

// Invocation is one run of a command line.
type Invocation struct {
	Args     []string // without the name of the program
	Env      []string // as from os.Environ
	In       io.Reader
	Out, Err io.Writer
}

// Getenv returns a variable of Env, or nothing if it is not set.
func (inv *Invocation) Getenv(name string) string {
	for i := len(inv.Env) - 1; i >= 0; i-- { // the last one counts, as in os/exec
		k, v, ok := strings.Cut(inv.Env[i], "=")
		if ok && (k == name || runtime.GOOS == "windows" && strings.EqualFold(k, name)) {
			return v
		}
	}
	return ""
}

// Handler runs a command line.
type Handler func(ctx context.Context, inv *Invocation) error

// Middleware adds something around a Handler, or answers instead of it.
type Middleware func(next Handler) Handler

// Chain wraps h. The first middleware is the outermost.
func Chain(h Handler, m ...Middleware) Handler {
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	return h
}

// Main runs h for this process, and ends it with the exit code. Ctrl-C ends the
// context; a second one ends the process at once.
func Main(h Handler) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	context.AfterFunc(ctx, stop)
	os.Exit(Code(Chain(h, Errors(""))(ctx, &Invocation{
		Args: os.Args[1:], Env: os.Environ(), In: os.Stdin, Out: os.Stdout, Err: os.Stderr,
	})))
}

// Error is a failure with what to tell the user about it.
type Error struct {
	Command string // the full command, such as "tool env set"
	Hint    string // what may help, on a line of its own
	Code    int    // the exit code, 1 if it is 0
	Err     error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return "failed"
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// ExitError ends the program with a code. There is nothing left to say about it.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit code %d", e.Code) }

// Code is the exit code for an error: 0 without one, and 1 if it has none.
func Code(err error) int {
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	var e *Error
	if errors.As(err, &e) {
		return cmp.Or(e.Code, 1)
	}
	return 1
}

// Errors prints errors, and returns an ExitError in their place. Their line
// starts with the command of an Error, else with name.
func Errors(name string) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, inv *Invocation) error {
			err := next(ctx, inv)
			var exit *ExitError
			if err == nil || errors.As(err, &exit) {
				return err
			}
			var e *Error
			hint := ""
			command := name
			if errors.As(err, &e) {
				command, hint = cmp.Or(e.Command, name), e.Hint
			}
			if command != "" {
				command += ": "
			}
			fmt.Fprintf(inv.Err, "%s%v\n", command, err)
			if hint != "" {
				fmt.Fprintln(inv.Err, hint)
			}
			return &ExitError{Code(err)}
		}
	}
}

// Commands answers some commands itself, and passes all others on. A handler
// gets the arguments after the name of its command.
func Commands(m map[string]Handler) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, inv *Invocation) error {
			if len(inv.Args) > 0 {
				if h, ok := m[inv.Args[0]]; ok {
					own := *inv
					own.Args = inv.Args[1:]
					return h(ctx, &own)
				}
			}
			return next(ctx, inv)
		}
	}
}
