package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceLicenseCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "license",
		Aliases: []string{"licence"},
		Short:   "The instance's enterprise licence (shows it when run on its own)",
		Long: `An enterprise licence turns organizations on. The server checks the key in
with the licence service when it is set, at start and once a day after
that, sending the key, the instance id, the server version and three
counts: organizations, active people and identities. Nothing else leaves
the server, and without a key it contacts nothing.

When a licence runs out the instance keeps every organization working,
access, enforcement and ways out included, but refuses growth: new
organizations, members, policy changes. A key set on the server with
HEARTHKEY_LICENSE_KEY wins over one set here, and cannot be changed from
here.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return showLicense(cmd, g) },
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "show",
			Short: "Show where the licence stands and how the last check-in went",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return showLicense(cmd, g) },
		},
		newInstanceLicenseSetCmd(g),
		newInstanceLicenseCheckInCmd(g),
		newInstanceLicenseRmCmd(g),
	)
	return cmd
}

func showLicense(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	l, err := client.GetLicense(cmd.Context())
	if err != nil {
		return err
	}
	return printLicense(cmd, g, l)
}

// printLicense renders a licence: its state first, then what it is bound
// to and when it runs out, then the last check-in and what it sent.
func printLicense(cmd *cobra.Command, g *globals, l api.License) error {
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), l)
	}
	pairs := [][2]string{
		{"state", licenseState(l)},
		{"key", licenseKeySource(l)},
	}
	if l.LicenseID != nil {
		pairs = append(pairs, [2]string{"licence id", *l.LicenseID})
	}
	pairs = append(pairs,
		[2]string{"organizations", enabledText(l.Features.Organizations)},
		[2]string{"subscription ends", dateOrDash(l.SubscriptionEndsAt)},
		[2]string{"lease valid until", dateOrDash(l.LeaseValidUntil)},
	)
	if l.RevokedAt != nil {
		pairs = append(pairs, [2]string{"revoked", dateOrDash(l.RevokedAt)})
	}
	if l.GraceEndsAt != nil {
		pairs = append(pairs, [2]string{"grace ends", dateOrDash(l.GraceEndsAt)})
	}
	if c := l.LastCheckIn; c != nil {
		pairs = append(pairs,
			[2]string{"last check-in", c.At.Local().Format("2006-01-02 15:04") + " · " + c.Outcome},
			[2]string{"reported", strconv.Itoa(c.Counts.Organizations) + " organizations · " +
				strconv.Itoa(c.Counts.ActivePeople) + " active people · " + strconv.Itoa(c.Counts.Identities) + " identities"},
		)
	} else {
		pairs = append(pairs, [2]string{"last check-in", ui.Dim("never")})
	}
	_, _ = fmt.Fprint(cmd.OutOrStdout(), ui.KeyValues(pairs))
	return nil
}

// licenseState puts the state into words, with when it changes next.
func licenseState(l api.License) string {
	switch l.State {
	case api.LicenseCommunity:
		return "community (no licence)"
	case api.LicenseLicensed:
		return "licensed"
	case api.LicenseGrace:
		if l.GraceEndsAt != nil {
			return "grace: renew before " + l.GraceEndsAt.Local().Format("2006-01-02") + ", when organizations stop growing"
		}
		return "grace: renew soon, or organizations stop growing"
	case api.LicenseLapsed:
		return "lapsed: organizations keep working but cannot grow"
	}
	return string(l.State)
}

// licenseKeySource says where the key comes from, and so whether this
// CLI can change it.
func licenseKeySource(l api.License) string {
	switch {
	case l.KeyFromEnvironment:
		return "HEARTHKEY_LICENSE_KEY on the server (read-only here)"
	case l.LicenseID == nil && l.LastCheckIn == nil:
		// No licence and no check-in recorded: no key is installed. (With
		// none and organizations still there, the state is lapsed, not
		// community, so the state alone does not say.)
		return ui.Dim("none")
	}
	return "set with hk instance license set"
}

func enabledText(b bool) string {
	if b {
		return "enabled"
	}
	return "not enabled"
}

func dateOrDash(t *time.Time) string {
	if t == nil {
		return ui.Dim("-")
	}
	return t.Local().Format("2006-01-02")
}

// licenseHint adds the way forward to the licence routes' refusals.
func licenseHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case api.ErrLicenseInvalid:
		return withHint(err, "The key is not one the licence service accepts, or it has been revoked; check it against the licence portal, copied whole (- reads it from standard input)")
	case api.ErrLicenseBoundElsewhere:
		return withHint(err, "The key is bound to another instance; move it to this one on the licence portal, then try again")
	case api.ErrLicenseReadOnly:
		return withHint(err, "The server reads its key from HEARTHKEY_LICENSE_KEY, which wins; change or unset it where the server runs")
	case api.ErrLicenseServiceUnreachable:
		return withHint(err, "The server could not reach the licence service, or could not verify its answer; check its outbound HTTPS (and HTTPS_PROXY), then run `hk instance license check-in`")
	}
	return err
}
