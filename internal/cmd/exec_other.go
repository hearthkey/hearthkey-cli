//go:build !unix

package cmd

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// runProcess runs path as a child, forwarding interrupts and exiting with
// its status. Platforms without execve get the same behaviour one process
// removed.
func runProcess(path string, argv, env []string) error {
	c := exec.Command(path, argv[1:]...) //nolint:gosec // the command is the user's own arguments
	c.Env = env
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	if err := c.Start(); err != nil {
		return err
	}
	go func() {
		for s := range sigs {
			_ = c.Process.Signal(s)
		}
	}()
	err := c.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	return err
}
