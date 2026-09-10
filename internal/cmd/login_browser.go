package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

// browserLogin runs the browser flow: start a login request, show the link,
// then take the session from whichever arrives first: the browser posting
// straight to a local port, the server answering a poll, or a token pasted
// into the terminal. Every token is verified against the server before it is
// accepted, so a stray request to the local port cannot log this CLI in as
// someone else.
func (g *globals) browserLogin(ctx context.Context, out io.Writer, in io.Reader, opts browserLoginOptions) (api.Session, error) {
	client := api.New(g.serverURL(), "")
	status, err := client.Status(ctx)
	if err != nil {
		return api.Session{}, err
	}
	// The UI may be served elsewhere (a Vite dev server, a separate host);
	// links and the callback's allowed origin both follow it.
	webURL := strings.TrimRight(status.WebURL, "/")
	if webURL == "" {
		webURL = g.serverURL()
	}
	start, err := client.StartCLILogin(ctx, loginLabel())
	if err != nil {
		return api.Session{}, err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return api.Session{}, fmt.Errorf("open local callback port: %w", err)
	}
	defer func() { _ = listener.Close() }()
	port := listener.Addr().(*net.TCPAddr).Port

	link := fmt.Sprintf("%s/cli-login?id=%s&port=%d", webURL, url.QueryEscape(start.ID), port)
	headline := opts.headline
	if headline == "" {
		headline = "Open this link in your browser to log in:"
	}
	_, _ = fmt.Fprintln(out, headline)
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "  "+ui.Title.Render(link))
	_, _ = fmt.Fprintln(out)
	if opts.open && openInBrowser(link) {
		_, _ = fmt.Fprintln(out, ui.Muted.Render("Your browser should have opened. Approve the login there."))
	}
	_, _ = fmt.Fprintln(out, ui.Muted.Render("Waiting for approval… If the browser cannot reach this terminal, paste the token it shows here."))

	ctx, cancel := context.WithDeadline(ctx, start.ExpiresAt)
	defer cancel()

	// Each source verifies its token and reports a session, or a fatal error.
	type outcome struct {
		session api.Session
		err     error
	}
	results := make(chan outcome, 3)
	verify := func(token string) (api.Session, error) {
		me, err := api.New(g.serverURL(), token).Me(ctx)
		if err != nil {
			return api.Session{}, err
		}
		if me.Type != "user" {
			return api.Session{}, errors.New("token does not belong to a user")
		}
		return api.Session{Token: token, ExpiresAt: me.TokenExpiresAt, User: api.User{ID: me.ID, Email: me.Email, DisplayName: me.DisplayName}}, nil
	}

	// 1. The browser posts the token to this process directly.
	srv := &http.Server{Handler: callbackHandler(webURL, start.ID, func(token string) {
		if sess, err := verify(token); err == nil {
			results <- outcome{session: sess}
		}
	}), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(listener) }()
	defer func() { _ = srv.Close() }()

	// 2. Polling the server, for when the browser cannot reach this machine.
	go func() {
		interval := time.Duration(max(start.PollInterval, 1)) * time.Second
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			poll, err := client.PollCLILogin(ctx, start.ID, start.Secret)
			if err != nil {
				var apiErr *api.Error
				if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
					// Claimed through another path, or gone; stop polling quietly.
					return
				}
				continue
			}
			switch poll.Status {
			case "approved":
				results <- outcome{session: api.Session{Token: poll.Token, ExpiresAt: derefTime(poll.ExpiresAt), User: derefUser(poll.User)}}
				return
			case "denied":
				results <- outcome{err: errors.New("login was denied in the browser")}
				return
			case "expired":
				results <- outcome{err: errors.New("login request expired")}
				return
			}
		}
	}()

	// 3. A token pasted into the terminal.
	if interactive() {
		go func() {
			line, err := bufio.NewReader(in).ReadString('\n')
			if err != nil && line == "" {
				return
			}
			token := strings.TrimSpace(line)
			if token == "" {
				return
			}
			sess, err := verify(token)
			if err != nil {
				results <- outcome{err: fmt.Errorf("pasted token was rejected: %w", err)}
				return
			}
			results <- outcome{session: sess}
		}()
	}

	select {
	case <-ctx.Done():
		return api.Session{}, errors.New("timed out waiting for the browser login")
	case r := <-results:
		if r.err != nil {
			return api.Session{}, r.err
		}
		// Claim the row so no sealed copy of the token lingers on the server.
		claimCtx, claimCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer claimCancel()
		_, _ = client.PollCLILogin(claimCtx, start.ID, start.Secret)
		return r.session, nil
	}
}

// callbackHandler accepts the browser's POST with the token. The web UI's
// origin is allowed by CORS; the id in the body must match the request this CLI
// started, and the caller verifies the token before trusting it.
func callbackHandler(webURL, id string, deliver func(token string)) http.Handler {
	origin := webURL
	if u, err := url.Parse(webURL); err == nil && u.Host != "" {
		origin = u.Scheme + "://" + u.Host
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		switch {
		case r.Method == http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
			return
		case r.Method != http.MethodPost || r.URL.Path != "/callback":
			http.NotFound(w, r)
			return
		}
		var body struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil || body.ID != id || body.Token == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		deliver(body.Token)
	})
}

// loginLabel names this terminal in the approval page: user@host.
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
