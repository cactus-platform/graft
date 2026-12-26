package graft

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"

	"github.com/cactus-platform/graft/cambium"
)

// start runs a program. Where the system can, the program replaces this process.
func start(program string, inv *cambium.Invocation) error {
	if inv.In == os.Stdin && inv.Out == os.Stdout && inv.Err == os.Stderr {
		if err := replace(program, inv); !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	// Ctrl-C reaches the child too, which decides what to do. This only waits,
	// however often it is pressed.
	ignored := make(chan os.Signal, 1)
	signal.Notify(ignored, os.Interrupt)
	defer signal.Stop(ignored)
	c := exec.Command(program, inv.Args...)
	c.Env, c.Stdin, c.Stdout, c.Stderr = inv.Env, inv.In, inv.Out, inv.Err
	err := c.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 { // ended by a signal
			code = 1
		}
		return &cambium.ExitError{Code: code}
	}
	return err
}
