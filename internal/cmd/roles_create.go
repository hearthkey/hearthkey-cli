package cmd

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// starterDocument is what "roles create --edit" opens with: a rule to change
// rather than an empty file.
const starterDocument = `[
  {
    "subject": "secrets",
    "action": ["describeSecret", "readValue"],
    "conditions": {"environment": {"$in": ["dev"]}, "secretPath": {"$glob": "/**"}}
  }
]`

// editorNote leads the first editor buffer. It is a comment, so it is
// dropped again when the document is read back.
const editorNote = `Rules for this role. Subjects: secrets, secret-folders, environments,
member, identity, groups, role, project. Conditions: environment,
secretPath, secretName, with $eq, $neq, $in and $glob.
Save an empty file to cancel.`

func newRolesCreateCmd(g *globals, c *contextFlags) *cobra.Command {
	var name, description, file, from string
	var edit bool
	cmd := &cobra.Command{
		Use:   "create SLUG (--file FILE | --from ROLE | --edit)",
		Short: "Create a custom role from a permissions document",
		Long: `The rules come from a JSON file ("-" for standard input), from another
role (--from, built-in roles included), or from $EDITOR (--edit). An
editor session that the server refuses reopens with the reason as a
comment at the top; save an empty file to cancel.`,
		Example: `  hk roles create jellyfin-operator --name "Jellyfin operator" --file rules.json
  hk roles show viewer --json | hk roles create auditor --file -
  hk roles create jellyfin-operator --edit`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := oneDocumentSource(file, from, edit); err != nil {
				return err
			}
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			req := api.RoleRequest{Slug: args[0]}
			if cmd.Flags().Changed("name") {
				req.Name = &name
			} else {
				req.Name = &args[0]
			}
			if cmd.Flags().Changed("description") {
				req.Description = &description
			}
			doc, err := documentSource(cmd, client, p.in(), file, from, json.RawMessage(starterDocument))
			if err != nil {
				return err
			}
			role, err := saveRole(doc, edit, func(d json.RawMessage) (api.Role, error) {
				req.Permissions = d
				return client.CreateRole(ctx, p.in(), req)
			})
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), role)
			}
			ui.Successf(cmd.OutOrStdout(), "created the role %s in %s", role.Slug, p.label)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "name to show the role under")
	cmd.Flags().StringVar(&description, "description", "", "what the role is for")
	cmd.Flags().StringVar(&file, "file", "", "permissions document as JSON (\"-\" for stdin)")
	cmd.Flags().StringVar(&from, "from", "", "start from another role's rules")
	cmd.Flags().BoolVar(&edit, "edit", false, "write the rules in $EDITOR")
	return cmd
}

// oneDocumentSource refuses a create that names no rules, or several sets of
// them.
func oneDocumentSource(file, from string, edit bool) error {
	given := 0
	for _, set := range []bool{file != "", from != "", edit} {
		if set {
			given++
		}
	}
	if given != 1 {
		return errors.New("give the rules with one of --file, --from or --edit")
	}
	return nil
}

// documentSource is the document a command starts from: a file, another
// role's rules, or the fallback an editor session opens with.
func documentSource(cmd *cobra.Command, client *api.Client, in api.Container, file, from string, fallback json.RawMessage) (json.RawMessage, error) {
	switch {
	case file != "":
		return readDocument(cmd, file)
	case from != "":
		role, err := findRole(cmd.Context(), client, in, from)
		if err != nil {
			return nil, err
		}
		return role.Permissions, nil
	}
	return fallback, nil
}

// saveRole sends the document, through an editor session when --edit was
// given; either way the role the server returns comes back.
func saveRole(doc json.RawMessage, edit bool, save func(json.RawMessage) (api.Role, error)) (api.Role, error) {
	if !edit {
		return save(doc)
	}
	var role api.Role
	err := editDocument(doc, editorNote, func(d json.RawMessage) error {
		var err error
		role, err = save(d)
		return err
	})
	return role, err
}
