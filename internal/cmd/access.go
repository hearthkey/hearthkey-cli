package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// subjectSecrets is what a check is about unless --subject says otherwise.
const subjectSecrets = "secrets"

func newAccessCmd(g *globals) *cobra.Command {
	c := &contextFlags{}
	cmd := &cobra.Command{
		Use:   "access",
		Short: "Ask what a member may do in a project, and why",
		Long: `check answers one question about one member and exits 0 when the action
is allowed, 1 when it is denied and 2 when it could not ask, so a script
can gate on it. list prints every rule a member has, with where each one
came from.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	// Both halves of the context: an address may name the environment
	// itself, and --env names it for a command that does not.
	c.bind(cmd.PersistentFlags())
	cmd.AddCommand(newAccessCheckCmd(g, c), newAccessListCmd(g, c))
	return cmd
}

func newAccessCheckCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var action, subject string
	cmd := &cobra.Command{
		Use:   "check (--user USER | --identity IDENTITY | --group GROUP) --action ACTION [--subject SUBJECT] [ENV:]ADDRESS",
		Short: "Say whether a member may do something, and which rules decided it",
		Long: `Exits 0 when the action is allowed and 1 when it is denied, so a script
can gate on it; anything that stops the question being asked exits 2.

ADDRESS is a folder path and a key for secrets (jellyfin/DB_PASSWORD) and
a folder path for the other subjects. For secrets the environment goes in
front of it with a colon, prod:/jellyfin/DB_PASSWORD, or comes from --env
and the usual layers. A folder is the project's, in no environment, so a
secret-folders check takes none.`,
		Example: `  hk access check --user sam@example.com --action readValue prod:/jellyfin/DB_ROOT_PASSWORD
  hk access check --identity jellyfin --action create --subject secret-folders /jellyfin`,
		Args: checkArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if action == "" {
				return cannotCheck(errors.New("name the action to check with --action, such as readValue"))
			}
			env, address := splitEnvAddress(args[0])
			takesEnv := slices.Contains(conditionDimensions[subject], condEnvironment)
			if env != "" && !takesEnv {
				return cannotCheck(fmt.Errorf("%s takes no environment: drop %q from the address", subject, env+":"))
			}
			path, name, err := checkResource(subject, address)
			if err != nil {
				return cannotCheck(err)
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return cannotCheck(err)
			}
			resolved, err := who.resolve(ctx, client, p.ref)
			if err != nil {
				return cannotCheck(err)
			}
			if env == "" && takesEnv {
				env, _ = g.localEnvironment(c)
			}
			if env == "" && takesEnv {
				return cannotCheck(g.noEnvironment(ctx, client, p))
			}
			res, err := client.CheckPermission(ctx, p.ref, api.PermissionCheckRequest{
				Subject: resolved.Principal, On: subject, Action: action,
				Environment: env, SecretPath: path, SecretName: name,
			})
			if err != nil {
				return cannotCheck(err)
			}
			out := cmd.OutOrStdout()
			if g.json() {
				if err := ui.JSON(out, res); err != nil {
					return cannotCheck(err)
				}
			} else {
				printCheck(cmd, res, resolved.label, action, subject, p.label, env, address)
			}
			if !res.Allowed {
				// The answer is on standard output; the exit status is the
				// other half of it.
				return denied()
			}
			return nil
		},
	}
	who.bind(cmd.Flags())
	cmd.Flags().StringVar(&action, "action", "", "action to check, such as describeSecret, readValue, create, edit or delete")
	cmd.Flags().StringVar(&subject, "subject", subjectSecrets, "subject the action is on")
	// A question that cannot be asked exits 2, however it failed.
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return cannotCheck(err) })
	return cmd
}

// checkArgs gives a usage error of "access check" the same exit status as
// any other way of not getting an answer.
func checkArgs(args cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, in []string) error { return cannotCheck(args(cmd, in)) }
}

// splitEnvAddress reads the optional ENV: in front of an address. The colon
// only counts before the first slash, so prod:/jellyfin/KEY names an
// environment and a key with a colon in it does not.
func splitEnvAddress(raw string) (env, address string) {
	colon := strings.Index(raw, ":")
	if colon <= 0 {
		return "", raw
	}
	if slash := strings.Index(raw, "/"); slash >= 0 && slash < colon {
		return "", raw
	}
	return raw[:colon], raw[colon+1:]
}

// checkResource reads the address as the subject's resource: a folder and a
// key for secrets, a folder for everything else.
func checkResource(subject, address string) (path, name string, err error) {
	if subject == subjectSecrets {
		addr, err := parseAddress(address)
		if err != nil {
			return "", "", err
		}
		return addr.Path, addr.Key, nil
	}
	path, err = cleanFolderPath(address)
	return path, "", err
}

// printCheck renders the answer: the verdict, the rules that decided it and
// the rule that settles a disagreement.
func printCheck(cmd *cobra.Command, res api.PermissionCheckResult, who, action, subject, project, env, address string) {
	out := cmd.OutOrStdout()
	verdict, style := "DENIED", ui.Fail
	if res.Allowed {
		verdict, style = "ALLOWED", ui.OK
	}
	where := project + " " + address
	if env != "" {
		where = project + " " + env + ":" + address
	}
	_, _ = fmt.Fprintln(out, style.Render(verdict)+"  "+ui.Clean(strings.Join([]string{who, action, subject, where}, " · ")))
	rows := make([][]string, 0, len(res.Matched))
	for _, m := range res.Matched {
		rows = append(rows, []string{m.Effect, sourceLabel(m.Source, m.Slug), viaLabel(m.Via), strconv.Itoa(m.RuleIndex + 1), rulePermission(m.Rule)})
	}
	if len(rows) > 0 {
		_, _ = fmt.Fprintln(out, ui.Table([]string{"EFFECT", "SOURCE", "VIA", "RULE", "PERMISSION"}, rows))
	}
	_, _ = fmt.Fprintln(out, ui.Clean(reasonLine(res)))
}

// reasonLine says in one sentence why the answer is what it is.
func reasonLine(res api.PermissionCheckResult) string {
	switch res.Reason {
	case "forbidden":
		return "Forbid wins."
	case "no_rule":
		return "No rule matches."
	case "allowed":
		return "An allow rule matches and none forbids."
	}
	return res.Reason
}

// sourceLabel is the SOURCE cell of "access check" and "access list": a
// role names itself the way "members list" does (the built-in "member"
// role shown as "developer"), and a privilege by its own slug.
func sourceLabel(source, slug string) string {
	if source == "role" {
		slug = roleLabel(slug)
	}
	return source + " " + slug
}

// viaLabel says how a rule reaches the member: directly, or through a
// group.
func viaLabel(via string) string {
	if slug, ok := strings.CutPrefix(via, "group:"); ok {
		return "group " + slug
	}
	if via == "" {
		return "direct"
	}
	return via
}
