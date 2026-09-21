package cmd

import (
	"bytes"
	"context"
	"errors"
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
