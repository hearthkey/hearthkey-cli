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
		Short: "Ask what a member may do in a project or an organization, and why",
		Long: `check answers one question about one member and exits 0 when the action
is allowed, 1 when it is denied and 2 when it could not ask, so a script
can gate on it. list prints every rule a member has, with where each one
came from: their own roles and privileges, their groups', what the
project's organization gives them, and the organization's guardrails.

With --org ORG both ask about the organization itself (its people,
identities, groups, roles and policy) rather than a project.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	// Both halves of the context: an address may name the environment
	// itself, and --env names it for a command that does not.
	c.bind(cmd.PersistentFlags())
	c.bindOrg(cmd.PersistentFlags())
	cmd.AddCommand(newAccessCheckCmd(g, c), newAccessListCmd(g, c))
	return cmd
}

func newAccessCheckCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var action, subject string
	cmd := &cobra.Command{
		Use:   "check (--user USER | --identity IDENTITY | --group GROUP) --action ACTION [--subject SUBJECT] ([ENV:]ADDRESS | --org ORG)",
		Short: "Say whether a member may do something, and which rules decided it",
		Long: `Exits 0 when the action is allowed and 1 when it is denied, so a script
can gate on it; anything that stops the question being asked exits 2.

ADDRESS is a folder path and a key for secrets (jellyfin/DB_PASSWORD) and
a folder path for the other subjects. For secrets the environment goes in
front of it with a colon, prod:/jellyfin/DB_PASSWORD, or comes from --env
and the usual layers. A folder is the project's, in no environment, so a
secret-folders check takes none.

With --org the question is about the organization, so there is no
ADDRESS and --subject names one of its subjects: organization, member,
identity, groups, project, role or policy.`,
		Example: `  hk access check --user sam@example.com --action readValue prod:/jellyfin/DB_ROOT_PASSWORD
  hk access check --identity jellyfin --action create --subject secret-folders /jellyfin
  hk access check --org acme --user dana@example.com --subject project --action create`,
		Args: checkArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if action == "" {
				return cannotCheck(errors.New("name the action to check with --action, such as readValue"))
			}
			if c.org != "" {
				return checkOrganization(cmd, g, c, who, action, subject, args)
			}
			if len(args) != 1 {
				return cannotCheck(errors.New("name the secret or folder to check, such as prod:/jellyfin/DB_PASSWORD"))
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
			resolved, err := who.resolve(ctx, client, p.in())
			if err != nil {
				return cannotCheck(err)
			}
			if env == "" && takesEnv {
				env, _ = g.localEnvironment(c)
			}
			if env == "" && takesEnv {
				return cannotCheck(g.noEnvironment(ctx, client, p))
			}
			res, err := client.CheckPermission(ctx, p.in(), api.PermissionCheckRequest{
				Subject: resolved.Principal, On: subject, Action: action,
				Environment: env, SecretPath: path, SecretName: name,
			})
			if err != nil {
				return cannotCheck(err)
			}
			where := p.label + " " + address
			if env != "" {
				where = p.label + " " + env + ":" + address
			}
			return answerCheck(cmd, g, res, resolved.label, action, subject, where, false)
		},
	}
	who.bind(cmd.Flags())
	cmd.Flags().StringVar(&action, "action", "", "action to check, such as describeSecret, readValue, create, edit or delete")
	cmd.Flags().StringVar(&subject, "subject", subjectSecrets, "subject the action is on")
	// A question that cannot be asked exits 2, however it failed.
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return cannotCheck(err) })
	return cmd
}

// checkOrganization is "access check --org": one question about the
// organization itself, which has no environments, folders or keys.
func checkOrganization(cmd *cobra.Command, g *globals, c *contextFlags, who principalFlags, action, subject string, args []string) error {
	ctx := cmd.Context()
	if len(args) > 0 {
		return cannotCheck(fmt.Errorf("an organization has no secrets or folders: drop %q, or check it in a project with --project", args[0]))
	}
	if c.env != "" {
		return cannotCheck(errors.New("an organization has no environments: drop --env"))
	}
	if !cmd.Flags().Changed("subject") {
		return cannotCheck(errors.New("name what the check is about with --subject: organization, member, identity, groups, project, role or policy"))
	}
	client, p, err := g.projectFor(ctx, c)
	if err != nil {
		return cannotCheck(err)
	}
	resolved, err := who.resolve(ctx, client, p.in())
	if err != nil {
		return cannotCheck(err)
	}
	res, err := client.CheckPermission(ctx, p.in(), api.PermissionCheckRequest{Subject: resolved.Principal, On: subject, Action: action})
	if err != nil {
		return cannotCheck(err)
	}
	return answerCheck(cmd, g, res, resolved.label, action, subject, "org "+p.label, true)
}

// answerCheck prints a check's answer and turns it into the exit status.
func answerCheck(cmd *cobra.Command, g *globals, res api.PermissionCheckResult, who, action, subject, where string, org bool) error {
	out := cmd.OutOrStdout()
	if g.json() {
		if err := ui.JSON(out, res); err != nil {
			return cannotCheck(err)
		}
	} else {
		printCheck(cmd, res, who, action, subject, where, org)
	}
	if !res.Allowed {
		// The answer is on standard output; the exit status is the other
		// half of it.
		return denied()
	}
	return nil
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
// the rule that settles a disagreement. org is an organization's check,
// whose roles are organization roles.
func printCheck(cmd *cobra.Command, res api.PermissionCheckResult, who, action, subject, where string, org bool) {
	out := cmd.OutOrStdout()
	verdict, style := "DENIED", ui.Fail
	if res.Allowed {
		verdict, style = "ALLOWED", ui.OK
	}
	_, _ = fmt.Fprintln(out, style.Render(verdict)+"  "+ui.Clean(strings.Join([]string{who, action, subject, where}, " · ")))
	rows := make([][]string, 0, len(res.Matched))
	for _, m := range res.Matched {
		rows = append(rows, []string{m.Effect, sourceLabel(m.Source, m.Slug, org), viaLabel(m.Via), strconv.Itoa(m.RuleIndex + 1), rulePermission(m.Rule)})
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
// role shown as "developer"), and a privilege or a guardrail by its own
// slug. An organization's own roles keep their names: its member is not
// the project role the web UI calls developer.
func sourceLabel(source, slug string, org bool) string {
	if source == "role" && !org {
		slug = roleLabel(slug)
	}
	return source + " " + slug
}

// viaLabel says how a rule reaches the member: directly, through a group,
// through the project's organization ("org acme"), through a group's
// membership of it ("org acme, group platform"), or as one of its
// guardrails, which bind everyone in its projects ("guardrail of org
// acme").
func viaLabel(via string) string {
	if via == "" || via == "direct" {
		return "direct"
	}
	if rest, ok := strings.CutPrefix(via, "guardrail:"); ok {
		org, _, _ := strings.Cut(rest, "/")
		return "guardrail of org " + org
	}
	parts := strings.Fields(via)
	for i, part := range parts {
		switch {
		case strings.HasPrefix(part, "organization:"):
			parts[i] = "org " + strings.TrimPrefix(part, "organization:")
		case strings.HasPrefix(part, "group:"):
			parts[i] = "group " + strings.TrimPrefix(part, "group:")
		}
	}
	return strings.Join(parts, ", ")
}
