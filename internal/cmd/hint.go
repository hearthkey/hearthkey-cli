package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/fang"
)

// hintedError is an error with one or more hint lines: short sentences that
// point at the way forward, meant to be read after the error itself. Error
// renders the classic "sentence, then indented hints" shape that callers
// and tests already read from err.Error(); RenderError is what keeps that
// shape on a real terminal too, where fang would otherwise fold the hints'
// leading whitespace away and glue them to the sentence before them.
type hintedError struct {
	err   error
	hints []string
}

func (e *hintedError) Error() string {
	s := e.err.Error()
	for _, h := range e.hints {
		s += "\n  " + h
	}
	return s
}

func (e *hintedError) Unwrap() error { return e.err }

// withHint attaches one or more hint lines to err, each printed on its own
// indented line after the error sentence. A nil err returns nil, so a hint
// function can wrap a call's error return unconditionally.
func withHint(err error, hints ...string) error {
	if err == nil {
		return nil
	}
	return &hintedError{err: err, hints: hints}
}

// errorHints returns the hint lines err carries, or nil when it has none.
func errorHints(err error) []string {
	var he *hintedError
	if errors.As(err, &he) {
		return he.hints
	}
	return nil
}

// RenderError is the [fang.ErrorHandler] main.go registers. For an error
// with no hints it is exactly [fang.DefaultErrorHandler]. For a hinted
// error (see withHint) it prints the sentence and then each hint on its
// own line: fang.DefaultErrorHandler renders the whole message through one
// width-wrapped, whitespace-collapsing style, which is what loses the
// newline between a sentence and its hint on a real terminal.
func RenderError(w io.Writer, styles fang.Styles, err error) {
	hints := errorHints(err)
	if len(hints) == 0 {
		fang.DefaultErrorHandler(w, styles, err)
		return
	}
	var he *hintedError
	errors.As(err, &he)

	_, _ = fmt.Fprintln(w, styles.ErrorHeader.String())
	_, _ = fmt.Fprintln(w, styles.ErrorText.Render(he.err.Error()))
	for i, h := range hints {
		if i == len(hints)-1 && !strings.HasSuffix(h, ".") {
			h += "."
		}
		// UnsetTransform: fang's ErrorText style title-cases the first word
		// of whatever it renders, which is right for the error sentence but
		// would wrongly re-case a hint's own first word (e.g. a backtick'd
		// command) now that each hint is rendered on its own.
		_, _ = fmt.Fprintln(w, styles.ErrorText.UnsetTransform().Render(h))
	}
	_, _ = fmt.Fprintln(w)
}
