//go:build unix

package cmd

import "syscall"

// execve is the system call, swapped out by tests, which cannot survive a
// real one.
var execve = syscall.Exec

// runProcess replaces the current process with path so the command has the
// CLI's pid, its signals and its exit code. It returns only on failure.
func runProcess(path string, argv, env []string) error {
	return execve(path, argv, env)
}
