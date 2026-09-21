package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// browserLoginOptions tune the flow's first line.
type browserLoginOptions struct {
	headline string
}

// browserLogin runs the browser flow the way a device flow does: start a
// login request, show the link and the user code, then poll the server until
// the person has typed the code into the approval page and approved. The code
// is never part of the link, so a link on its own approves nothing, and the
// session token travels only from the server to this process: the browser
// never holds it. The browser is never opened by this process: the person
// needs the code in front of them first, and the link stays in the terminal
// to copy.
func (g *globals) browserLogin(ctx context.Context, out io.Writer, opts browserLoginOptions) (api.Session, error) {
	// The session token comes back over this connection, so the transport
	// rule applies here as it does to sending one.
	server, source, _ := g.serverOrigin()
	if err := g.checkTransport(server); err != nil {
		return api.Session{}, err
	}
	// Say which server this is before anything else, so a server chosen by
	// a project file is in plain view at the one moment it matters.
	_, _ = fmt.Fprintln(out, "Logging in to "+server+" "+ui.Muted.Render("(from "+source+")"))
	client := api.New(server, "")
	status, err := client.Status(ctx)
	if err != nil {
		return api.Session{}, err
	}
	webURL := webURLFor(status, g.serverURL())
	start, err := client.StartCLILogin(ctx, loginLabel())
	if err != nil {
		return api.Session{}, err
	}
	if start.UserCode == "" {
		// An older server approves on the link alone, which is exactly what
		// the code exists to prevent; do not log in through it.
		return api.Session{}, errors.New("the server did not return a user code for the login; it is older than this CLI and needs updating")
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
	_, _ = fmt.Fprintln(out, "  "+ui.Title.Render(ui.Clean(start.UserCode)))
	_, _ = fmt.Fprintln(out)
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

// webURLFor is where the web UI lives: the server says so when the UI is
// served somewhere else (a Vite dev server, a separate host), and otherwise
// it is the server this client is talking to. Every link the CLI builds
// follows it.
func webURLFor(status api.Status, serverURL string) string {
	if status.WebURL != "" {
		return strings.TrimRight(status.WebURL, "/")
	}
	return strings.TrimRight(serverURL, "/")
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
