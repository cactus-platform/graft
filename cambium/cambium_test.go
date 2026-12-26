package cambium_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cactus-platform/graft/cambium"
)

func say(s string) cambium.Middleware {
	return func(next cambium.Handler) cambium.Handler {
		return func(ctx context.Context, inv *cambium.Invocation) error {
			inv.Out.Write([]byte(s + ">"))
			defer inv.Out.Write([]byte("<" + s))
			return next(ctx, inv)
		}
	}
}

func run(h cambium.Handler, args ...string) (out, errs string, err error) {
	var o, e bytes.Buffer
	err = h(context.Background(), &cambium.Invocation{Args: args, In: strings.NewReader(""), Out: &o, Err: &e})
	return o.String(), e.String(), err
}

func echo(_ context.Context, inv *cambium.Invocation) error {
	inv.Out.Write([]byte(strings.Join(inv.Args, " ")))
	return nil
}

func TestTheFirstMiddlewareIsTheOutermost(t *testing.T) {
	out, _, err := run(cambium.Chain(echo, say("a"), say("b")), "x")
	if err != nil || out != "a>b>x<b<a" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestAMiddlewareCanStopTheChain(t *testing.T) {
	refused := errors.New("refused")
	stop := func(cambium.Handler) cambium.Handler {
		return func(context.Context, *cambium.Invocation) error { return refused }
	}
	out, _, err := run(cambium.Chain(echo, say("a"), stop, say("b")), "x")
	if !errors.Is(err, refused) || out != "a><a" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		code int
		said string
	}{
		{"none", nil, 0, ""},
		{"plain", errors.New("broken"), 1, "tool: broken\n"},
		{"of a command", &cambium.Error{Command: "tool env set", Hint: "see: tool env set --help", Code: 2, Err: errors.New("no name")}, 2,
			"tool env set: no name\nsee: tool env set --help\n"},
		{"without a code", &cambium.Error{Err: errors.New("broken")}, 1, "tool: broken\n"},
		{"empty", &cambium.Error{Code: 3}, 3, "tool: failed\n"},
		{"already said", &cambium.ExitError{Code: 7}, 7, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := func(context.Context, *cambium.Invocation) error { return c.err }
			_, said, err := run(cambium.Chain(h, cambium.Errors("tool")))
			if got := cambium.Code(err); got != c.code || said != c.said {
				t.Fatalf("%d %q", got, said)
			}
		})
	}
}

func TestCommandsAnswersItsOwnAndPassesTheRest(t *testing.T) {
	h := cambium.Chain(echo, cambium.Commands(map[string]cambium.Handler{
		"use": func(_ context.Context, inv *cambium.Invocation) error {
			inv.Out.Write([]byte("using " + strings.Join(inv.Args, ",")))
			return nil
		},
	}))
	for args, want := range map[string]string{
		"use 1.0 --x": "using 1.0,--x",
		"deploy use":  "deploy use",
		"":            "",
	} {
		if out, _, err := run(h, strings.Fields(args)...); err != nil || out != want {
			t.Errorf("%q: %q %v", args, out, err)
		}
	}
}

func TestGetenv(t *testing.T) {
	inv := &cambium.Invocation{Env: []string{"A=1", "B=x=y", "A=2"}}
	if inv.Getenv("A") != "2" || inv.Getenv("B") != "x=y" || inv.Getenv("C") != "" {
		t.Fatal(inv.Getenv("A"), inv.Getenv("B"), inv.Getenv("C"))
	}
}
