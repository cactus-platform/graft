package cambium_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/cactus-platform/graft/cambium"
)

func ExampleChain() {
	hello := func(_ context.Context, inv *cambium.Invocation) error {
		if len(inv.Args) == 0 {
			return &cambium.Error{Code: 2, Hint: "usage: hello <name>", Err: errors.New("who is it?")}
		}
		_, err := fmt.Fprintln(inv.Out, "hello", strings.Join(inv.Args, " "))
		return err
	}
	loud := func(next cambium.Handler) cambium.Handler {
		return func(ctx context.Context, inv *cambium.Invocation) error {
			for i, a := range inv.Args {
				inv.Args[i] = strings.ToUpper(a)
			}
			return next(ctx, inv)
		}
	}
	h := cambium.Chain(hello, cambium.Errors("hello"), loud)
	run := func(args ...string) {
		err := h(context.Background(), &cambium.Invocation{Args: args, Out: os.Stdout, Err: os.Stdout})
		fmt.Println("exit code", cambium.Code(err))
	}
	run("ada")
	run()
	// Output:
	// hello ADA
	// exit code 0
	// hello: who is it?
	// usage: hello <name>
	// exit code 2
}
