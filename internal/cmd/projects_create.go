package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsCreateCmd(g *globals) *cobra.Command {
	var slug, description, color, envsFrom, org string
	var envFlags []string
	var use bool
	cmd := &cobra.Command{
		Use:   "create NAME [--slug SLUG] [--description TEXT] [--color COLOR] [--env SLUG[=NAME]]... [--envs-from PROJECT] [--org ORG] [--use]",
		Short: "Create a project",
		Long: `Creates a project with the given environments, dev, staging and prod by
default, or, with --envs-from, another project's environment slugs, names
and order. Needs the instance permission to create projects: instance
admins have it, and anyone an admin has granted it with "hk instance grant".
Without --color the server picks one of its colours at random.

--org creates the project in an organization, which needs its own
project:create permission there (its admins hold it). A user an
organization owns creates projects in that organization only, and needs
no --org.`,
		Example: `  hk projects create "Billing service" --env dev --env prod=Production --use`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(envFlags) > 0 && envsFrom != "" {
				return errors.New("give --env or --envs-from, not both")
			}
			if cmd.Flags().Changed("color") {
				if err := oneOf("--color", color, api.ProjectColors); err != nil {
					return err
				}
			}
			req := api.CreateProjectRequest{Name: args[0], Slug: slug, Description: description, Color: color, EnvironmentsFrom: envsFrom}
			for _, raw := range envFlags {
				e, err := parseEnvFlag(raw)
				if err != nil {
					return err
				}
				req.Environments = append(req.Environments, e)
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if org != "" {
				o, err := client.GetOrganization(cmd.Context(), org)
				if err != nil {
					return err
				}
				req.OrganizationID = o.ID
			}
			p, err := client.CreateProject(cmd.Context(), req)
			if err != nil {
				return projectCreatePermissionHint(err)
			}
			if use {
				if err := g.useProject(p, "", false); err != nil {
					return err
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), p)
			}
			out := cmd.OutOrStdout()
			ui.Successf(out, "created project %s (%s) with environments %s", p.Slug, p.Name, strings.Join(envSlugs(p.Environments), ", "))
			if p.Organization != nil {
				_, _ = fmt.Fprintln(out, ui.Clean("It belongs to the organization "+p.Organization.Slug+"."))
			}
			var notes []string
			if slices.Contains(p.Roles, "admin") {
				notes = append(notes, "You are its admin.")
			}
			if use {
				notes = append(notes, "It is now your default project.")
			}
			if len(notes) > 0 {
				_, _ = fmt.Fprintln(out, strings.Join(notes, " "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "URL-safe slug (defaults to the name, lowercased and hyphenated)")
	cmd.Flags().StringVar(&description, "description", "", "description")
	cmd.Flags().StringVar(&color, "color", "", "colour the project is shown in: "+strings.Join(api.ProjectColors, ", ")+" (random when omitted)")
	cmd.Flags().StringArrayVar(&envFlags, "env", nil, "environment to create, SLUG or SLUG=NAME (repeatable, in order; replaces the default dev, staging, prod)")
	cmd.Flags().StringVar(&envsFrom, "envs-from", "", "copy another project's environment slugs, names and order, instead of --env")
	cmd.Flags().StringVar(&org, "org", "", "create it in this organization, by slug or id")
	cmd.Flags().BoolVar(&use, "use", false, "make the new project the default, as \"hk projects use\" would")
	return cmd
}

// parseEnvFlag reads one --env value: SLUG or SLUG=NAME. The name defaults
// to the slug.
func parseEnvFlag(raw string) (api.NewEnvironmentRequest, error) {
	slug, name, found := strings.Cut(raw, "=")
	if slug == "" {
		return api.NewEnvironmentRequest{}, fmt.Errorf("--env %q: give a slug, as in dev or dev=Development", raw)
	}
	if !found || name == "" {
		name = slug
	}
	return api.NewEnvironmentRequest{Slug: slug, Name: name}, nil
}

// projectCreatePermissionHint adds who to ask to the server's refusal, so a
// member without the instance permission to create projects is not left to
// guess.
func projectCreatePermissionHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "permission_denied" {
		return err
	}
	if subj, _ := apiErr.Params["subject"].(string); subj != "project" {
		return err
	}
	if act, _ := apiErr.Params["action"].(string); act != "create" {
		return err
	}
	return withHint(err, "Creating projects needs the project:create permission: instance admins hold it and grant it with `hk instance grant --user USER --permission project:create`; in an organization, its admins hold it and grant it with `hk members grant --org ORG --user USER SLUG --permission project:create`")
}
