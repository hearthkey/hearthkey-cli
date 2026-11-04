package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsCreateCmd(g *globals) *cobra.Command {
	var slug, description, admin string
	var noMail bool
	cmd := &cobra.Command{
		Use:   "create NAME [--slug SLUG] [--description TEXT] [--admin EMAIL|me] [--no-mail]",
		Short: "Create an organization with its first admin",
		Long: `Needs the instance permission to create organizations (instance admins
hold it; "hk instance grant --permission organization:create" gives it)
and organizations turned on in the server (HEARTHKEY_ORGANIZATIONS=true).

--admin names the first admin: me (the default), the email of an existing
instance-level user, who becomes an external member with the admin role,
or a new address, which is invited as a user the organization owns. The
invitation link is printed once, as "hk users invite" does.`,
		Example: `  hk orgs create Acme --admin ops@acme.example`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			req := api.CreateOrganizationRequest{Name: args[0], Slug: slug, Description: description}
			if req.FirstAdmin, err = firstAdmin(cmd.Context(), client, admin); err != nil {
				return err
			}
			if noMail {
				if req.FirstAdmin == nil || req.FirstAdmin.Type != api.FirstAdminEmail {
					return errors.New("--no-mail is for a first admin who is invited by email")
				}
				off := false
				req.SendMail = &off
			}
			res, err := client.CreateOrganization(cmd.Context(), req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), res)
			}
			o := res.Organization
			ui.Successf(cmd.OutOrStdout(), "created organization %s (%s)", o.Slug, o.Name)
			if inv := res.Invite; inv != nil {
				printLinkResult(cmd, g, "invite", inv.User.FirstName, inv.User.Email, inv.Link, inv.LinkExpiresAt, inv.MailSent,
					"hk users resend-invite --org "+o.Slug+" "+inv.User.Email)
			} else if req.FirstAdmin != nil && req.FirstAdmin.Type == api.FirstAdminUser {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Clean(admin+" is its admin, as an external member."))
			} else {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "You are its admin.")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "URL-safe slug (defaults to the name, lowercased and hyphenated)")
	cmd.Flags().StringVar(&description, "description", "", "description")
	cmd.Flags().StringVar(&admin, "admin", "", "first admin: me (the default), an existing user's email, or a new address to invite")
	cmd.Flags().BoolVar(&noMail, "no-mail", false, "do not mail an invited first admin even if SMTP is configured; only print the link")
	return cmd
}

// firstAdmin reads --admin: nil (the caller) for "" or "me", an existing
// instance-level user found in the directory by their exact address, or an
// invitation to a new one.
func firstAdmin(ctx context.Context, client *api.Client, admin string) (*api.FirstAdmin, error) {
	if admin == "" || admin == "me" {
		return nil, nil
	}
	if !strings.Contains(admin, "@") {
		return nil, fmt.Errorf("--admin takes me or an email address, not %q", admin)
	}
	users, err := client.SearchDirectory(ctx, admin)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if strings.EqualFold(u.Email, admin) {
			return &api.FirstAdmin{Type: api.FirstAdminUser, ID: u.ID}, nil
		}
	}
	return &api.FirstAdmin{Type: api.FirstAdminEmail, Email: admin}, nil
}
