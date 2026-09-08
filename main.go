// Command hearthkey is the Hearthkey command line client. It is also installed as `hk`.
package main

import (
	"context"
	"os"

	"github.com/charmbracelet/fang"

	"github.com/hearthkey/hearthkey-cli/internal/cmd"
	"github.com/hearthkey/hearthkey-cli/internal/version"
)

func main() {
	if err := fang.Execute(
		context.Background(),
		cmd.New(),
		fang.WithVersion(version.Version),
		fang.WithCommit(version.Commit),
	); err != nil {
		os.Exit(1)
	}
}
