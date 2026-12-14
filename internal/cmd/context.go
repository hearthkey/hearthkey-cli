package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// The variables that name the project and environment to work in, beside
// HEARTHKEY_SERVER.
const (
	envProject     = "HEARTHKEY_PROJECT"
	envEnvironment = "HEARTHKEY_ENVIRONMENT"
)

// contextFlags are -p/--project and -e/--env, and --org on the groups that
// can act on an organization instead of a project. They are registered on
// the command groups that act inside a project rather than on the root,
// because nothing global is scoped to one.
type contextFlags struct {
	project string
	env     string
	org     string
}

func (c *contextFlags) bind(fs *pflag.FlagSet) {
	c.bindProject(fs)
	c.bindEnv(fs)
}

// bindProject binds -p/--project alone, for a command group that acts on a
// project rather than inside one of its environments ("hk envs", "hk
// roles"), or that names an environment another way: "hk members" cannot
// take the pair, since its --env is the environment a rule is about, not
// the one the command acts in.
func (c *contextFlags) bindProject(fs *pflag.FlagSet) {
	fs.StringVarP(&c.project, "project", "p", "", "project to act on (overrides "+envProject+", .hearthkey.json and the config file)")
}

// bindOrg binds --org, for "hk members", "hk roles" and "hk access": the
// organization to act on instead of a project. There is no saved
// organization, so it is only ever the flag.
func (c *contextFlags) bindOrg(fs *pflag.FlagSet) {
	fs.StringVar(&c.org, "org", "", "organization to act on instead of a project, by slug or id (excludes --project)")
}

// bindEnv binds -e/--env alone.
func (c *contextFlags) bindEnv(fs *pflag.FlagSet) {
	fs.StringVarP(&c.env, "env", "e", "", "environment to act on (overrides "+envEnvironment+", .hearthkey.json and the config file)")
}

// projectRef is the project a command acts in. ref addresses it in a
// request and is the id when .hearthkey.json recorded one, so a renamed
// project still resolves; label names it in output and source says which
// layer answered. For "hk members", "hk roles" and "hk access" given --org,
// it is the organization instead, and org is set.
type projectRef struct {
	ref    string
	label  string
	source string
	org    bool
}

// in is where the command's memberships, roles and checks live.
func (p projectRef) in() api.Container {
	if p.org {
		return api.InOrganization(p.ref)
	}
	return api.InProject(p.ref)
}

// workingContext is the project and environment one command acts in: the
// scope a request carries, and the project as a person names it.
type workingContext struct {
	scope   api.Scope
	project projectRef
}

// errNoProjects is the caller having no project at all rather than not
// having chosen one.
var errNoProjects = errors.New("you are not a member of any project; create one with `hk projects create`")

// ambiguousProjectError is several memberships and nothing naming which.
type ambiguousProjectError struct {
	projects []string
}

func (e *ambiguousProjectError) Error() string {
	return "no project chosen: pass --project, set " + envProject +
		", or run `hk config set project SLUG` (--local to write it beside your code). You are a member of " +
		strings.Join(e.projects, ", ")
}

// noEnvironmentError is a command that needs an environment when nothing
// names one. Nothing guesses "prod", so the project's environments are
// listed instead.
type noEnvironmentError struct {
	project string
	envs    []string
}

func (e *noEnvironmentError) Error() string {
	msg := "no environment chosen: pass --env, set " + envEnvironment +
		", or run `hk config set environment SLUG` (--local to write it beside your code)"
	if len(e.envs) > 0 {
		msg += ". " + e.project + " has " + strings.Join(e.envs, ", ")
	}
	return msg
}

// localProject answers from the four layers that need no request: the flag,
// the environment, .hearthkey.json and the user config. c may be nil for a
// command that has no context flags.
func (g *globals) localProject(c *contextFlags) (projectRef, bool) {
	if c != nil && c.project != "" {
		return projectRef{ref: c.project, label: c.project, source: "--project"}, true
	}
	if v := os.Getenv(envProject); v != "" {
		return projectRef{ref: v, label: v, source: envProject}, true
	}
	if g.local.Project != "" || g.local.ProjectID != "" {
		p := projectRef{ref: g.local.Project, label: g.local.Project, source: g.localFrom.Project}
		if g.local.ProjectID != "" {
			p.ref = g.local.ProjectID
			if p.label == "" {
				p.label = g.local.ProjectID
			}
		}
		return p, true
	}
	if g.cfg.Project != "" || g.cfg.ProjectID != "" {
		path, _ := config.Path()
		p := projectRef{ref: g.cfg.Project, label: g.cfg.Project, source: path}
		if g.cfg.ProjectID != "" {
			p.ref = g.cfg.ProjectID
			if p.label == "" {
				p.label = g.cfg.ProjectID
			}
		}
		return p, true
	}
	return projectRef{}, false
}

// localEnvironment answers from the same four layers; it returns "" when
// none of them names an environment.
func (g *globals) localEnvironment(c *contextFlags) (env, source string) {
	switch {
	case c != nil && c.env != "":
		return c.env, "--env"
	case os.Getenv(envEnvironment) != "":
		return os.Getenv(envEnvironment), envEnvironment
	case g.local.Environment != "":
		return g.local.Environment, g.localFrom.Environment
	case g.cfg.Environment != "":
		path, _ := config.Path()
		return g.cfg.Environment, path
	}
	return "", ""
}

// maxProjectsNamed keeps the "which project?" refusal to one readable line.
const maxProjectsNamed = 8

// resolveProject is localProject, falling back to the caller's single
// membership when no layer names a project. It is an error to have several
// and name none, and errNoProjects to have none at all.
func (g *globals) resolveProject(ctx context.Context, client *api.Client, c *contextFlags) (projectRef, error) {
	if p, ok := g.localProject(c); ok {
		return p, nil
	}
	list, err := client.ListProjects(ctx, api.ProjectFilter{}, api.Page{})
	if err != nil {
		return projectRef{}, err
	}
	projects := list.Items
	switch len(projects) {
	case 0:
		return projectRef{}, errNoProjects
	case 1:
		p := projects[0]
		return projectRef{ref: p.ID, label: p.Slug, source: "your only project"}, nil
	}
	slugs := make([]string, 0, len(projects))
	for _, p := range projects[:min(len(projects), maxProjectsNamed)] {
		slugs = append(slugs, p.Slug)
	}
	if len(projects) > maxProjectsNamed {
		slugs = append(slugs, "…")
	}
	return projectRef{}, &ambiguousProjectError{projects: slugs}
}

// resolveContext resolves both halves for a command that acts on secrets:
// the project, then the environment inside it.
func (g *globals) resolveContext(ctx context.Context, client *api.Client, c *contextFlags) (workingContext, error) {
	p, err := g.resolveProject(ctx, client, c)
	if err != nil {
		return workingContext{}, err
	}
	env, _ := g.localEnvironment(c)
	if env == "" {
		return workingContext{}, g.noEnvironment(ctx, client, p)
	}
	return workingContext{scope: api.Scope{Project: p.ref, Environment: env}, project: p}, nil
}

// noEnvironment builds the refusal that lists what the project does have.
// A server that cannot answer that still gets a refusal, without the list.
func (g *globals) noEnvironment(ctx context.Context, client *api.Client, p projectRef) error {
	envs, err := client.ListEnvironments(ctx, p.ref)
	if err != nil {
		return &noEnvironmentError{project: p.label}
	}
	slugs := make([]string, 0, len(envs))
	for _, e := range envs {
		slugs = append(slugs, e.Slug)
	}
	return &noEnvironmentError{project: p.label, envs: slugs}
}

// pathFlags are --path and -r, shared by "hk secrets list", "hk run" and
// "hk export".
type pathFlags struct {
	paths     []string
	recursive bool
}

func (p *pathFlags) bind(fs *pflag.FlagSet) {
	p.bindDefault(fs, "the root folder")
}

// bindDefault is bind for a command whose folders default to something
// other than the root folder when no --path is given; byDefault says what.
func (p *pathFlags) bindDefault(fs *pflag.FlagSet, byDefault string) {
	fs.StringArrayVar(&p.paths, "path", nil, "folder to read, with or without the leading slash (repeatable; "+byDefault+" by default)")
	fs.BoolVarP(&p.recursive, "recursive", "r", false, "include the folders beneath each --path")
}

// selected is the folders to read, normalised and in the order given, which
// is what decides a variable name collision. No --path is fallback when it
// names any folders, otherwise the root folder.
func (p *pathFlags) selected(fallback []string) ([]string, error) {
	if len(p.paths) == 0 {
		if len(fallback) > 0 {
			return fallback, nil
		}
		return []string{"/"}, nil
	}
	out := make([]string, 0, len(p.paths))
	for _, raw := range p.paths {
		path, err := cleanFolderPath(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, path)
	}
	return out, nil
}

// hostPlaceholder stands for the machine's short hostname in the paths of
// .hearthkey.json, so one file serves every host that shares it.
const hostPlaceholder = "{host}"

// hostname names the machine for hostPlaceholder. A variable so tests can
// name it.
var hostname = os.Hostname

// localPaths is the folders .hearthkey.json names for "hk run" and "hk
// export" given no --path, normalised, with {host} replaced by the machine's
// short hostname (its name up to the first dot); nil when no file names
// any.
func (g *globals) localPaths() ([]string, error) {
	if len(g.local.Paths) == 0 {
		return nil, nil
	}
	host := ""
	out := make([]string, 0, len(g.local.Paths))
	for _, raw := range g.local.Paths {
		if strings.Contains(raw, hostPlaceholder) {
			if host == "" {
				name, err := hostname()
				if err != nil {
					return nil, fmt.Errorf("%s in %s: %w", hostPlaceholder, g.localFrom.Paths, err)
				}
				if host, _, _ = strings.Cut(name, "."); host == "" {
					return nil, fmt.Errorf("%s in %s: this machine has no hostname", hostPlaceholder, g.localFrom.Paths)
				}
			}
			raw = strings.ReplaceAll(raw, hostPlaceholder, host)
		}
		path, err := cleanFolderPath(raw)
		if err != nil {
			return nil, fmt.Errorf("paths in %s: %w", g.localFrom.Paths, err)
		}
		out = append(out, path)
	}
	return out, nil
}

// cleanFolderPath normalises a folder path to one leading slash and no
// trailing one. A segment that is empty, "." or ".." is refused: it would
// otherwise address something else once it reached a URL.
func cleanFolderPath(raw string) (string, error) {
	if raw == "" || raw == "/" {
		return "/", nil
	}
	segments := strings.Split(strings.Trim(raw, "/"), "/")
	for _, s := range segments {
		if err := checkSegment(s, raw); err != nil {
			return "", err
		}
	}
	return "/" + strings.Join(segments, "/"), nil
}

func checkSegment(s, whole string) error {
	switch s {
	case "":
		return fmt.Errorf("empty folder name in %q", whole)
	case ".", "..":
		return fmt.Errorf("folder paths are absolute, not relative: %q has a %q in it", whole, s)
	}
	return nil
}

// parseAddress splits an ADDRESS into the folder path and the key. The
// leading slash is optional and a bare key is in the root folder:
// jellyfin/DB_PASSWORD, /jellyfin/db/PASSWORD and TZ are all addresses.
func parseAddress(raw string) (api.Address, error) {
	if raw == "" || raw == "/" {
		return api.Address{}, errors.New("give an address: a key such as TZ, or a folder path and a key such as jellyfin/DB_PASSWORD")
	}
	segments := strings.Split(strings.TrimPrefix(raw, "/"), "/")
	key := segments[len(segments)-1]
	if key == "" {
		return api.Address{}, fmt.Errorf("an address ends with the key, as in jellyfin/DB_PASSWORD, not a slash: %q", raw)
	}
	if err := checkSegment(key, raw); err != nil {
		return api.Address{}, err
	}
	folders := segments[:len(segments)-1]
	for _, s := range folders {
		if err := checkSegment(s, raw); err != nil {
			return api.Address{}, err
		}
	}
	return api.Address{Path: "/" + strings.Join(folders, "/"), Key: key}, nil
}
