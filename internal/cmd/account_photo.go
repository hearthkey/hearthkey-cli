package cmd

import (
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// maxPhotoSize mirrors the server's own limit (P2 §4), so an oversized file
// is refused here before it ever reaches the network.
const maxPhotoSize = 5 << 20 // 5 MiB

func newAccountPhotoCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "photo",
		Short: "Manage your profile photo",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newAccountPhotoSetCmd(g), newAccountPhotoRmCmd(g))
	return cmd
}

func newAccountPhotoSetCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "set FILE",
		Short: "Upload a profile photo (\"-\" for standard input)",
		Long: `FILE is JPEG, PNG or WebP, up to 5 MiB; the server crops it square from the
centre and scales it. The content type is sniffed from the bytes, never
guessed from the file name.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := readPhoto(cmd, args[0])
			if err != nil {
				return err
			}
			contentType := http.DetectContentType(data)
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			res, err := client.SetAccountPhoto(cmd.Context(), contentType, data)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), res)
			}
			out := cmd.OutOrStdout()
			ui.Successf(out, "photo updated")
			_, _ = fmt.Fprintln(out, ui.Muted.Render(resolveLink(g.serverURL(), res.PhotoURL)))
			return nil
		},
	}
}

func newAccountPhotoRmCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "rm",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove your profile photo",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.DeleteAccountPhoto(cmd.Context()); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed your photo")
			return nil
		},
	}
}

// readPhoto reads FILE, or standard input for "-", refusing anything over
// the server's own limit before it is sent.
func readPhoto(cmd *cobra.Command, file string) ([]byte, error) {
	var r io.Reader
	if file == "-" {
		r = cmd.InOrStdin()
	} else {
		f, err := os.Open(file) //nolint:gosec // the path is the user's own argument
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	data, err := io.ReadAll(io.LimitReader(r, maxPhotoSize+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}
	if len(data) > maxPhotoSize {
		return nil, fmt.Errorf("%s is larger than 5 MiB", file)
	}
	return data, nil
}
