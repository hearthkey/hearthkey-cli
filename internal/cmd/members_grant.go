package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// The actions --read and --write stand for.
var (
	readActions  = []string{"describeSecret", "readValue"}
	writeActions = []string{"describeSecret", "readValue", "create", "edit", "delete"}
)

func newMembersGrantCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var read, write, file, permission, temporarily string
	var envs []string
	cmd := &cobra.Command{
		Use:   "grant (--user USER | --identity IDENTITY | --group GROUP) SLUG (--read GLOB | --write GLOB | --file FILE | --org ORG --permission PERMISSION) [--env ENV]... [--for DURATION]",
		Short: "Give one member rules of their own, beside their roles",
		Long: `An additional privilege is a rule list that belongs to this membership
rather than to a role, so a one-off grant needs no one-off role. SLUG
names it within the membership.

--read and --write are the shorthand for one rule on secrets: the glob is
a folder path with an optional key glob after the last slash, so
/shared/TZ is the key TZ in /shared and /shared/** is everything under
/shared. --read grants describeSecret and readValue; --write adds create,
edit and delete. --env restricts the rule to an environment and can be
repeated; it is the rule's own condition, not an environment to act in.
Anything richer is a JSON document given with --file.

With --org, --read, --write and --file grant rules in every project the
organization owns, and --permission grants one of the organization's own
permissions instead: project:create (create projects it owns) or
identity:create (create identities it owns).`,
		Example: `  hk members grant --identity jellyfin shared-tz --read /shared/TZ --env prod
  hk members grant --user dana@example.com jellyfin-writer --write '/jellyfin/**' --for 7d
  hk members grant --org acme --user dana@example.com make-projects --permission project:create`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if err := checkTemporary(temporarily); err != nil {
				return err
			}
			if permission != "" && c.org == "" {
				return errors.New("--permission grants an organization permission; name the organization with --org")
			}
			doc, err := privilegeDocument(cmd, read, write, file, permission, envs)
			if err != nil {
				return err
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			resolved, err := who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.in(), resolved)
			if err != nil {
				return err
			}
			req := api.PrivilegeRequest{Slug: args[0], Permissions: doc, TemporaryRange: temporarily}
			if p.org {
				// On an organization, a permission of its own is the
				// organization's; rules in the project grammar apply in
				// every project it owns.
				req.Target = api.TargetProjects
				if permission != "" {
					req.Target = api.TargetScope
				}
			}
			privilege, err := client.CreatePrivilege(ctx, p.in(), member.ID, req)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if g.json() {
				return ui.JSON(out, privilege)
			}
			name := memberName(member, resolved)
			where := p.label
			if privilege.Target == api.TargetProjects {
				where = "every project " + p.label + " owns"
			}
			ui.Successf(out, "granted %s the privilege %s on %s:", name, privilege.Slug, where)
			rules, err := privilege.Rules()
			if err != nil {
				return err
			}
			for _, r := range rules {
				_, _ = fmt.Fprintln(out, "  "+ui.Clean(ruleLine(r)))
			}
			return nil
		},
	}
	who.bind(cmd.Flags())
	cmd.Flags().StringVar(&read, "read", "", "glob the member may describe and read")
	cmd.Flags().StringVar(&write, "write", "", "glob the member may also create, edit and delete")
	cmd.Flags().StringVar(&file, "file", "", "permissions document as JSON (\"-\" for stdin)")
	cmd.Flags().StringVar(&permission, "permission", "", "with --org: the organization permission to grant, project:create or identity:create")
	cmd.Flags().StringArrayVar(&envs, "env", nil, "environment the rule is restricted to (repeatable; every environment by default)")
	cmd.Flags().StringVar(&temporarily, "for", "", "grant it for this long only, such as 30m, 4h or 7d")
	return cmd
}

// orgPermissions are what --permission grants on an organization.
var orgPermissions = []string{"project:create", "identity:create"}

// privilegeDocument is the rules to grant: the shorthand of --read or
// --write, whatever --file holds, or the one rule --permission names.
func privilegeDocument(cmd *cobra.Command, read, write, file, permission string, envs []string) (json.RawMessage, error) {
	given := 0
	for _, set := range []bool{read != "", write != "", file != "", permission != ""} {
		if set {
			given++
		}
	}
	if given != 1 {
		return nil, errors.New("give the rules with one of --read, --write, --file or --permission")
	}
	if permission != "" {
		if len(envs) > 0 {
			return nil, errors.New("--env belongs to the --read and --write shorthand; an organization permission has no environment")
		}
		if err := oneOf("--permission", permission, orgPermissions); err != nil {
			return nil, err
		}
		return json.Marshal([]api.Rule{api.PermissionRule(permission)})
	}
	if file != "" {
		if len(envs) > 0 {
			return nil, errors.New("--env belongs to the --read and --write shorthand; a --file document carries its own conditions")
		}
		return readDocument(cmd, file)
	}
	glob, actions := read, readActions
	if write != "" {
		glob, actions = write, writeActions
	}
	rule, err := secretsRule(glob, actions, envs)
	if err != nil {
		return nil, err
	}
	return json.Marshal([]api.Rule{rule})
}

// secretsRule is the one rule --read and --write stand for: the address
// glob split at its last slash into a path glob and a key glob, and the
// environments the rule is restricted to.
func secretsRule(glob string, actions, envs []string) (api.Rule, error) {
	path, name, err := splitGlob(glob)
	if err != nil {
		return api.Rule{}, err
	}
	rule := api.Rule{Subject: "secrets", Action: actions, Conditions: map[string]any{}}
	switch len(envs) {
	case 0:
	case 1:
		rule.Conditions[condEnvironment] = envs[0]
	default:
		rule.Conditions[condEnvironment] = map[string]any{"$in": envs}
	}
	rule.Conditions[condPath] = globCondition(path)
	if name != "" {
		rule.Conditions[condName] = globCondition(name)
	}
	return rule, nil
}

// globCondition is a condition value: a plain value where there is nothing
// to match, and a $glob where there is.
func globCondition(v string) any {
	if strings.Contains(v, "*") {
		return map[string]any{"$glob": v}
	}
	return v
}

// splitGlob splits an address glob at its last slash into a folder glob and
// a key glob. A trailing ** is a path of its own: /shared/** is everything
// under /shared, whatever the key.
func splitGlob(glob string) (path, name string, err error) {
	if strings.TrimSpace(glob) == "" {
		return "", "", errors.New("give a glob, such as /shared/TZ or '/shared/**'")
	}
	segments := strings.Split(strings.TrimPrefix(glob, "/"), "/")
	last := segments[len(segments)-1]
	// cleanFolderPath normalises the folder half and refuses the segments
	// that would mean something else once they reached a rule.
	if last == "**" {
		path, err = cleanFolderPath(glob)
		return path, "", err
	}
	if err := checkSegment(last, glob); err != nil {
		return "", "", err
	}
	path, err = cleanFolderPath("/" + strings.Join(segments[:len(segments)-1], "/"))
	return path, last, err
}
