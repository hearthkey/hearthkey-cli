// Command hearthkey is the Hearthkey command line client. It is also installed as `hk`.
package main

import (
	"context"
	"io"
	"os"

	"github.com/charmbracelet/fang"

	"github.com/hearthkey/hearthkey-cli/internal/cmd"
	"github.com/hearthkey/hearthkey-cli/internal/version"
)

func main() {
	err := fang.Execute(
		context.Background(),
		cmd.New(),
		fang.WithVersion(version.Version),
		fang.WithCommit(version.Commit),
		fang.WithErrorHandler(func(w io.Writer, styles fang.Styles, err error) {
			// A command whose answer is its exit status, such as
			// "hk access check", has already printed what it found.
			if cmd.Quiet(err) {
				return
			}
			fang.DefaultErrorHandler(w, styles, err)
		}),
	)
	// Most failures are exit 1; a command that answers with a status of its
	// own says which.
	if code := cmd.ExitCode(err); code != 0 {
		os.Exit(code)
	}
}
