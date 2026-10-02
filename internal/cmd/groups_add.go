package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsAddCmd(g *globals) *cobra.Command {
	var users, identities []string
	cmd := &cobra.Command{
		Use:   "add GROUP (--user USER | --identity IDENTITY)...",
		Short: "Add users or identities to a group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(users) == 0 && len(identities) == 0 {
				return errors.New("give at least one --user or --identity")
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			subjects, labels, err := resolveSubjects(cmd.Context(), client, users, identities, nil)
			if err != nil {
				return err
			}
			for _, s := range subjects {
				if _, err := client.AddGroupMember(cmd.Context(), group.ID, s); err != nil {
					return err
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"group": group.Slug, "added": subjects})
			}
			ui.Successf(cmd.OutOrStdout(), "added %s to %s", strings.Join(labels, ", "), group.Slug)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&users, "user", nil, "user to add, by email or id (repeatable)")
	cmd.Flags().StringArrayVar(&identities, "identity", nil, "identity to add, by name or id (repeatable)")
	return cmd
}

// resolveSubjects turns --user and --identity values into principals, in the
// same order the flags were collected, together with a label for each fit
// for a success message. Identities resolve the way "hk identities" already
// does; users resolve by id directly or, for an email, through the admin
// user search. In an organization's group the instance's identities and the
// directory's people are asked too, since an instance-level principal may
// sit there as an external member. seated, when given, is the group's
// member list, asked first for an identity.
func resolveSubjects(ctx context.Context, client *api.Client, users, identities []string, seated []api.GroupMember) (subjects []api.Principal, labels []string, err error) {
	for _, u := range users {
		id, err := resolveUserID(ctx, client, u)
		if err != nil {
			return nil, nil, err
		}
		subjects = append(subjects, api.Principal{Type: api.PrincipalUser, ID: id})
		labels = append(labels, u)
	}
	for _, i := range identities {
		ident, ok := seatedIdentity(seated, i)
		if !ok {
			if ident, err = resolveMemberIdentity(ctx, client, i); err != nil {
				return nil, nil, err
			}
		}
		subjects = append(subjects, api.Principal{Type: api.PrincipalIdentity, ID: ident.ID})
		labels = append(labels, ident.Name)
	}
	return subjects, labels, nil
}

// seatedIdentity finds an identity by name or id among a group's members,
// which names even one the caller does not otherwise see (an organization's
// external identity, to its admin).
func seatedIdentity(members []api.GroupMember, ref string) (api.Identity, bool) {
	for _, m := range members {
		if m.Identity != nil && (m.Identity.Name == ref || m.Identity.ID == ref) {
			return api.Identity{ID: m.Identity.ID, Name: m.Identity.Name}, true
		}
	}
	return api.Identity{}, false
}

// resolveUserID resolves USER (an email or id) to a user id.
func resolveUserID(ctx context.Context, client *api.Client, ref string) (string, error) {
	if _, err := uuid.Parse(ref); err == nil {
		return ref, nil
	}
	if !strings.Contains(ref, "@") {
		return "", fmt.Errorf("--user must be an email or id, got %q", ref)
	}
	u, found, err := client.SearchUsersByEmail(ctx, ref)
	if err != nil {
		return "", err
	}
	if found {
		return u.ID, nil
	}
	if client.Organization() != "" {
		// An organization's group also seats instance-level people, who
		// become its external members: the directory finds them.
		if id, err := findUserByEmail(ctx, client, ref); err == nil {
			return id, nil
		}
	}
	return "", fmt.Errorf("no user with email %q", ref)
}
