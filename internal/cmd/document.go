package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// A permissions document is the rule list itself: what "hk roles show
// --json" prints, what "--file" reads, and what an editor session holds.

// errEmptyDocument is a document with nothing in it, which is how an editor
// session is cancelled.
var errEmptyDocument = errors.New("the document is empty")

// readDocument reads a permissions document from a file, or from standard
// input for "-".
func readDocument(cmd *cobra.Command, path string) (json.RawMessage, error) {
	var (
		raw []byte
		err error
	)
	if path == "-" {
		raw, err = io.ReadAll(cmd.InOrStdin())
	} else {
		raw, err = os.ReadFile(path) //nolint:gosec // the path is the person's own argument
	}
	if err != nil {
		return nil, err
	}
	return cleanDocument(raw)
}

// cleanDocument reads what a file or an editor session holds: the rule list
// itself, or a whole role as "-o json" prints it, with the leading comments
// an editor session carries dropped.
func cleanDocument(raw []byte) (json.RawMessage, error) {
	text := strings.TrimSpace(stripComments(string(raw)))
	if text == "" {
		return nil, errEmptyDocument
	}
	if strings.HasPrefix(text, "{") {
		var body struct {
			Permissions json.RawMessage `json:"permissions"`
		}
		if err := json.Unmarshal([]byte(text), &body); err != nil {
			return nil, fmt.Errorf("the document is not JSON: %w", err)
		}
		if len(body.Permissions) == 0 {
			return nil, errors.New(`the document is an object without a "permissions" list`)
		}
		text = string(body.Permissions)
	}
	if _, err := api.DecodeRules(json.RawMessage(text)); err != nil {
		return nil, err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(text)); err != nil {
		return nil, err
	}
	return compact.Bytes(), nil
}

// stripComments drops the leading "//" lines a document is reopened with.
// Only the leading run is dropped, so a "//" inside a rule stays where it is
// and is reported as the syntax error it is.
func stripComments(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") || strings.TrimSpace(line) == "" {
			continue
		}
		return strings.Join(lines[i:], "\n")
	}
	return ""
}

// indentDocument lays a document out for reading and editing.
func indentDocument(doc json.RawMessage) string {
	var out bytes.Buffer
	if err := json.Indent(&out, doc, "", "  "); err != nil {
		return string(doc)
	}
	return out.String()
}

// runEditor opens a file in the person's editor and waits for it. A
// variable so a test can stand in for one.
var runEditor = func(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return errors.New("no editor: set $EDITOR (or $VISUAL) to use --edit")
	}
	if !interactive() {
		return errors.New("--edit needs a terminal; use --file to supply the document instead")
	}
	ed := exec.Command(fields[0], append(fields[1:], path)...) //nolint:gosec // the command is the person's own $EDITOR
	ed.Stdin, ed.Stdout, ed.Stderr = os.Stdin, os.Stdout, os.Stderr
	return ed.Run()
}

// editDocument opens doc in an editor and hands what was saved to apply,
// until apply takes it. A document that is not a rule list, and one the
// server refuses as permissions_invalid, is reopened with the reason as a
// leading comment; saving an empty document cancels. note leads the first
// buffer, as the same kind of comment.
func editDocument(doc json.RawMessage, note string, apply func(json.RawMessage) error) error {
	text := indentDocument(doc)
	problem := note
	for {
		saved, err := editText(text, problem)
		if err != nil {
			return err
		}
		text = saved
		next, err := cleanDocument([]byte(saved))
		if errors.Is(err, errEmptyDocument) {
			return errors.New("cancelled: the document was left empty")
		}
		if err != nil {
			problem = err.Error()
			continue
		}
		err = apply(next)
		var apiErr *api.Error
		if errors.As(err, &apiErr) && apiErr.Code == api.ErrPermissionsInvalid {
			problem = permissionsProblem(apiErr)
			continue
		}
		return err
	}
}

// editText writes the document to a temporary file, opens it and returns
// what was saved. problem, when there is one, leads the file as a comment.
func editText(text, problem string) (string, error) {
	file, err := os.CreateTemp("", "hk-permissions-*.json")
	if err != nil {
		return "", err
	}
	path := file.Name()
	defer func() { _ = os.Remove(path) }()
	body := stripComments(text)
	if problem != "" {
		body = commentBlock(problem) + "\n" + body
	}
	if _, err := file.WriteString(body); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if err := runEditor(path); err != nil {
		return "", err
	}
	saved, err := os.ReadFile(path) //nolint:gosec // the path is the temporary file just written
	if err != nil {
		return "", err
	}
	return string(saved), nil
}

// commentBlock turns a reason into the comment a reopened document leads
// with.
func commentBlock(problem string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(ui.Clean(problem)), "\n") {
		b.WriteString("// " + line + "\n")
	}
	return b.String()
}

// permissionsProblem reads the server's permissions_invalid answer: which
// rule it objected to and why.
func permissionsProblem(err *api.Error) string {
	out := ui.Clean(err.Message)
	if index, ok := err.Params["index"].(float64); ok {
		out += fmt.Sprintf(" (rule %d", int(index)+1)
		if reason, ok := err.Params["reason"].(string); ok {
			out += ": " + ui.Clean(reason)
		}
		out += ")"
	}
	return out
}
