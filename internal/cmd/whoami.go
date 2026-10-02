package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newWhoamiCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the principal behind the stored token, and the project it works in",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if client.Token == "" {
				return errors.New("not logged in; run \"hk login\" (or \"hk init\" on a new server)")
			}
			me, err := client.Me(cmd.Context())
			if err != nil {
				return err
			}
			project, projectNote := g.defaultProject(cmd.Context(), client)
			environment, envSource := g.localEnvironment(nil)

			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), struct {
					api.Me
					Project     string `json:"project"`
					Environment string `json:"environment"`
				}{Me: me, Project: project.label, Environment: environment})
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(me.Name))+" "+ui.Muted.Render("at "+g.serverURL()))
			pairs := [][2]string{{"type", string(me.Type)}, {"id", me.ID}}
			if me.Email != "" {
				pairs = append(pairs, [2]string{"email", me.Email})
			}
			if me.ClientID != "" {
				pairs = append(pairs, [2]string{"client id", me.ClientID})
			}
			if me.InstanceRole != nil {
				pairs = append(pairs, [2]string{"instance role", string(*me.InstanceRole)})
			}
			if me.Organization != nil {
				pairs = append(pairs, [2]string{"organization", ownerText(me.Organization)})
			}
			if orgs := standingText(me.Organizations); orgs != "" {
				pairs = append(pairs, [2]string{"organizations", orgs})
			}
			if signedIn := signInLabel(me); signedIn != "" {
				pairs = append(pairs, [2]string{"signed in with", signedIn})
			}
			switch {
			case projectNote != "":
				pairs = append(pairs, [2]string{"project", ui.Dim(projectNote)})
			case project.label != "":
				pairs = append(pairs, [2]string{"project", withSource(project.label, project.source)})
			}
			pairs = append(pairs,
				[2]string{"environment", withSource(environment, envSource)},
				[2]string{"token expires", me.TokenExpiresAt.Local().Format(time.RFC1123)},
			)
			_, _ = fmt.Fprint(out, ui.KeyValues(pairs))
			return nil
		},
	}
}

// defaultProject is the project commands here would act in. Whoami reports
// what it found rather than failing on it: a note replaces the project when
// there is none to name, and a server that cannot answer leaves both empty.
func (g *globals) defaultProject(ctx context.Context, client *api.Client) (p projectRef, note string) {
	p, err := g.resolveProject(ctx, client, nil)
	var ambiguous *ambiguousProjectError
	switch {
	case err == nil:
		return p, ""
	case errors.Is(err, errNoProjects):
		return projectRef{}, "none yet; create one with `hk projects create`"
	case errors.As(err, &ambiguous):
		return projectRef{}, "not chosen, from " + strings.Join(ambiguous.projects, ", ")
	}
	return projectRef{}, ""
}

// signInWords name the ways a session proves who it is. An unknown method
// is shown as the server spelled it.
var signInWords = map[string]string{
	"pwd":      "password",
	"otp":      "TOTP code",
	"passkey":  "passkey",
	"recovery": "recovery code",
}

// signInLabel is the "signed in with" row: for a machine identity the
// server's authMethods always says "pwd" (a universal-auth token proves
// itself with a client secret, not a password, but is issued the same way
// a password login is), so that row says what actually proved it instead.
func signInLabel(me api.Me) string {
	if me.Type == api.PrincipalIdentity {
		return "client credentials"
	}
	return signInMethods(me.AuthMethods)
}

func signInMethods(methods []string) string {
	words := make([]string, 0, len(methods))
	for _, m := range methods {
		if w, ok := signInWords[m]; ok {
			words = append(words, w)
			continue
		}
		words = append(words, m)
	}
	return strings.Join(words, ", ")
}
