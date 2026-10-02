package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
)

// TestRenderErrorPutsHintOnItsOwnLine renders a hinted error through
// RenderError the way main.go's fang.WithErrorHandler does (fang.Execute
// calling the registered handler), and checks that the hint lands on its
// own line rather than glued to the error sentence, which is what fang's
// own width-wrapped, whitespace-collapsing ErrorText style does to a plain
// "sentence\n  hint" message on a real terminal.
func TestRenderErrorPutsHintOnItsOwnLine(t *testing.T) {
	// Fix fang's help/error width so the hint below cannot wrap and split
	// across lines on its own, which would be a false negative here.
	t.Setenv("__FANG_TEST_WIDTH", "200")

	const sentence = "folder_not_found: folder /jellyfin/db does not exist in prod"
	const hint = "Create it with `hk folders create /jellyfin/db`, or repeat with --create-folders"
	// fang's ErrorText style title-cases the first word of the error
	// sentence (as it does for every error, hinted or not); match on the
	// rest of the sentence so that is not mistaken for the bug under test.
	const sentenceTail = "folder /jellyfin/db does not exist in prod"

	root := &cobra.Command{
		Use: "hk",
		RunE: func(*cobra.Command, []string) error {
			return withHint(errors.New(sentence), hint)
		},
	}
	root.SetArgs(nil)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	if err := fang.Execute(context.Background(), root, fang.WithErrorHandler(RenderError), fang.WithoutVersion()); err == nil {
		t.Fatal("expected an error")
	}

	rendered := out.String()
	// The existing assertions about hint wording: the hint, worded exactly
	// as the hint function wrote it, appears in the rendered output.
	if !strings.Contains(rendered, sentenceTail) {
		t.Fatalf("rendered output lacks the error sentence:\n%s", rendered)
	}
	if !strings.Contains(rendered, hint) {
		t.Fatalf("rendered output lacks the hint:\n%s", rendered)
	}

	var sentenceLine, hintLine = -1, -1
	for i, line := range strings.Split(rendered, "\n") {
		if strings.Contains(line, sentenceTail) {
			sentenceLine = i
		}
		if strings.Contains(line, hint) {
			hintLine = i
		}
	}
	if sentenceLine == -1 || hintLine == -1 {
		t.Fatalf("could not locate sentence/hint lines in:\n%s", rendered)
	}
	if hintLine == sentenceLine {
		t.Fatalf("the hint is glued to the error sentence instead of on its own line: %q", rendered)
	}
}

// TestRenderErrorDoesNotRecaseUserSuppliedText is the other half of fang's
// ErrorText title-casing: it re-cases whichever word is first in the error
// sentence, which mangled a user-supplied value such as an email address
// when a message put that value first ("dana.dev@example.com is not a
// member..." rendered as "Dana.dev@Example.com is not a member..."). The
// CLI's own messages are worded so the value is never that first word;
// this proves the rendered output still shows it exactly as given.
func TestRenderErrorDoesNotRecaseUserSuppliedText(t *testing.T) {
	t.Setenv("__FANG_TEST_WIDTH", "200")

	const email = "dana.dev@example.com"
	root := &cobra.Command{
		Use: "hk",
		RunE: func(*cobra.Command, []string) error {
			return fmt.Errorf("no member of this project is %s; add them with `hk members add`", email)
		},
	}
	root.SetArgs(nil)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	if err := fang.Execute(context.Background(), root, fang.WithErrorHandler(RenderError), fang.WithoutVersion()); err == nil {
		t.Fatal("expected an error")
	}

	rendered := out.String()
	if !strings.Contains(rendered, email) {
		t.Fatalf("the user-supplied email was re-cased instead of rendered as given:\n%s", rendered)
	}
}

// TestRenderErrorEndsAHintOnce: the last hint gets a full stop only when it
// has none of its own.
func TestRenderErrorEndsAHintOnce(t *testing.T) {
	t.Setenv("__FANG_TEST_WIDTH", "200")
	root := &cobra.Command{
		Use: "hk",
		RunE: func(*cobra.Command, []string) error {
			return withHint(errors.New("refused"), "Sign in again.")
		},
	}
	root.SetArgs(nil)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	if err := fang.Execute(context.Background(), root, fang.WithErrorHandler(RenderError), fang.WithoutVersion()); err == nil {
		t.Fatal("expected an error")
	}
	if rendered := out.String(); !strings.Contains(rendered, "Sign in again.") || strings.Contains(rendered, "again..") {
		t.Fatalf("hint not ended once:\n%s", rendered)
	}
}
