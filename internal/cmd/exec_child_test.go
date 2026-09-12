//go:build unix

package cmd

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestRunChildExitStatus(t *testing.T) {
	sh := []string{"sh", "-c", "exit 3"}
	if code, err := runChild("/bin/sh", sh, os.Environ()); err != nil || code != 3 {
		t.Fatalf("exit 3: code %d err %v", code, err)
	}
	sh = []string{"sh", "-c", "kill -9 $$"}
	if code, err := runChild("/bin/sh", sh, os.Environ()); err != nil || code != 137 {
		t.Fatalf("killed by SIGKILL: code %d err %v, want 137", code, err)
	}
	if _, err := runChild("/no/such/binary", []string{"x"}, nil); err == nil {
		t.Fatal("missing binary accepted")
	}
}

func TestRunChildForwardsSIGTERM(t *testing.T) {
	// The child turns a forwarded TERM into exit 42; without forwarding it
	// would run until the test times out.
	sh := []string{"sh", "-c", `trap 'exit 42' TERM; while :; do sleep 0.05; done`}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
	code, err := runChild("/bin/sh", sh, os.Environ())
	if err != nil || code != 42 {
		t.Fatalf("code %d err %v, want 42", code, err)
	}
}
