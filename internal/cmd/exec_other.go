//go:build !unix

package cmd

import "os"

// runProcess runs path as a child and exits with its status. Platforms
// without execve get the same behaviour one process removed.
func runProcess(path string, argv, env []string) error {
	code, err := runChild(path, argv, env)
	if err != nil {
		return err
	}
	if code != 0 {
		os.Exit(code)
	}
	return nil
}
