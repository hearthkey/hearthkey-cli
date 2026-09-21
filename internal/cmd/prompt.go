package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/term"
)

// credentialFlags are shared by setup and login. A password given on the
// command line is visible in the process list, so scripts should prefer
// --password-stdin; interactive use gets a masked prompt.
type credentialFlags struct {
	email         string
	password      string
	passwordStdin bool
}

func (f *credentialFlags) bind(flags interface {
	StringVar(*string, string, string, string)
	BoolVar(*bool, string, bool, string)
}) {
	flags.StringVar(&f.email, "email", "", "email address (prompted when omitted)")
	flags.StringVar(&f.password, "password", "", "password (prompted when omitted; prefer --password-stdin in scripts)")
	flags.BoolVar(&f.passwordStdin, "password-stdin", false, "read the password from standard input")
}

// resolve fills in whatever was not given by flags: the password from stdin
// when asked, otherwise a form on the terminal. Without a terminal, missing
// values are an error that names the flags to use.
func (f *credentialFlags) resolve(stdin io.Reader, extra ...*huh.Input) error {
	if f.passwordStdin {
		if f.password != "" {
			return errors.New("use either --password or --password-stdin, not both")
		}
		pw, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read password from stdin: %w", err)
		}
		f.password = strings.TrimRight(pw, "\r\n")
	}

	var fields []huh.Field
	if f.email == "" {
		fields = append(fields, huh.NewInput().Title("Email").Value(&f.email).Validate(notBlank("email")))
	}
	if f.password == "" {
		fields = append(fields, huh.NewInput().Title("Password").EchoMode(huh.EchoModePassword).Value(&f.password).Validate(notBlank("password")))
	}
	for _, in := range extra {
		fields = append(fields, in)
	}
	if len(fields) == 0 {
		return nil
	}
	if !interactive() {
		return errors.New("no terminal to prompt on; pass --email and --password-stdin (or --password)")
	}
	if err := huh.NewForm(huh.NewGroup(fields...)).Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return errors.New("cancelled")
		}
		return err
	}
	return nil
}

func notBlank(what string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("%s is required", what)
		}
		return nil
	}
}

// interactive reports whether both stdin and stdout are terminals. It is a
// package variable so a test can reach the paths that only run on one, the
// way isLoopback and execve are swapped.
var interactive = func() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}
