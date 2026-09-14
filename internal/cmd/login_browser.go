package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// browserLoginOptions tune the flow's first line and whether a browser opens.
type browserLoginOptions struct {
	open     bool
	headline string
}

// browserLogin runs the browser flow the way a device flow does: start a
// login request, show the link and the user code, then poll the server until
// the person has typed the code into the approval page and approved. The code
// is never part of the link, so a link on its own approves nothing, and the
// session token travels only from the server to this process: the browser
// never holds it.
func (g *globals) browserLogin(ctx context.Context, out io.Writer, opts browserLoginOptions) (api.Session, error) {
	client := api.New(g.serverURL(), "")
	status, err := client.Status(ctx)
	if err != nil {
		return api.Session{}, err
	}
	// The UI may be served elsewhere (a Vite dev server, a separate host);
	// links follow it.
	webURL := strings.TrimRight(status.WebURL, "/")
	if webURL == "" {
		webURL = g.serverURL()
	}
	start, err := client.StartCLILogin(ctx, loginLabel())
	if err != nil {
		return api.Session{}, err
	}

	link := fmt.Sprintf("%s/cli-login?id=%s", webURL, url.QueryEscape(start.ID))
	headline := opts.headline
	if headline == "" {
		headline = "Open this link in your browser to log in:"
	}
	_, _ = fmt.Fprintln(out, headline)
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "  "+ui.Title.Render(link))
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "Then type this code on the page to approve this terminal:")
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "  "+ui.Title.Render(start.UserCode))
	_, _ = fmt.Fprintln(out)
	if opts.open && openInBrowser(link) {
		_, _ = fmt.Fprintln(out, ui.Muted.Render("Your browser should have opened."))
	}
	_, _ = fmt.Fprintln(out, ui.Muted.Render("Waiting for approval…"))

	ctx, cancel := context.WithDeadline(ctx, start.ExpiresAt)
	defer cancel()
	interval := time.Duration(max(start.PollInterval, 1)) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return api.Session{}, errors.New("timed out waiting for the browser login")
		case <-ticker.C:
		}
		poll, err := client.PollCLILogin(ctx, start.ID, start.Secret)
		if err != nil {
			var apiErr *api.Error
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
				return api.Session{}, errors.New("the login request is gone; run the command again")
			}
			continue
		}
		switch poll.Status {
		case "approved":
			return api.Session{Token: poll.Token, ExpiresAt: derefTime(poll.ExpiresAt), User: derefUser(poll.User)}, nil
		case "denied":
			return api.Session{}, errors.New("login was denied in the browser")
		case "expired":
			return api.Session{}, errors.New("login request expired")
		}
	}
}

// loginLabel names this terminal in the approval page: user@host. The page
// shows it as self-reported; the server records where the request came from.
func loginLabel() string {
	host, _ := os.Hostname()
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	switch {
	case name != "" && host != "":
		return name + "@" + host
	case host != "":
		return host
	}
	return name
}

// openInBrowser tries the platform's opener and reports whether it started.
// The link is built by this process from the configured server URL.
//
//nolint:gosec // G204: fixed opener binaries, argument is our own link
func openInBrowser(link string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
		cmd = exec.Command("xdg-open", link)
	}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return cmd.Start() == nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func derefUser(u *api.User) api.User {
	if u == nil {
		return api.User{}
	}
	return *u
}
