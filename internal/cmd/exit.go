package cmd

import "errors"

// The exit statuses of "hk access check", whose answer is its exit code: 0
// when the action is allowed, 1 when it is denied, 2 when the question
// could not be asked at all. Every other command keeps the single failure
// status.
const (
	exitDenied      = 1
	exitCannotCheck = 2
)

// exitError ends a command with a chosen exit status.
//
// It deliberately does not unwrap to the error it carries. The wrapper that
// turns a rejected token into "your session has expired" replaces the error
// it is given, and a session that has expired must never be read by a
// script as a denial.
type exitError struct {
	code int
	// message is empty when the command has already said what happened.
	message string
}

func (e *exitError) Error() string { return e.message }

// cannotCheck ends a check that could not be put to the server, keeping
// what went wrong.
func cannotCheck(err error) error {
	if err == nil {
		return nil
	}
	return &exitError{code: exitCannotCheck, message: err.Error()}
}

// denied ends a check whose answer was no. It prints nothing more: the
// answer is already on standard output and the status is the rest of it.
func denied() error { return &exitError{code: exitDenied} }

// ExitCode is the status the process ends with after err: none, the code
// the error names, or the single failure status.
func ExitCode(err error) int {
	var exit *exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.code
	}
	return 1
}

// Quiet reports whether the command has already reported the error itself,
// so nothing more should be printed for it.
func Quiet(err error) bool {
	var exit *exitError
	return errors.As(err, &exit) && exit.message == ""
}
