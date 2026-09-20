// Package export turns secrets into environment variables and writes them in
// the formats hk run and hk export share: the same key becomes the same
// variable name whichever way it reaches a process.
package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Var is one environment variable derived from a secret.
type Var struct {
	// Path and Key are where the secret lives, kept for messages.
	Path  string
	Key   string
	Name  string
	Value string
}

// Address renders the secret's address the way a person types it.
func (v Var) Address() string {
	if v.Path == "" || v.Path == "/" {
		return "/" + v.Key
	}
	return v.Path + "/" + v.Key
}

// Shadowed is a secret left out because one under a later --path took its
// variable name.
type Shadowed struct {
	Var Var
	By  Var
}

// Name maps a secret key to an environment variable name: / . and - become
// _, and a leading digit gets a _ in front. The folder is never part of the
// name, so /jellyfin/db/PASSWORD is PASSWORD wherever it was read from.
func Name(key string) string {
	name := strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(key)
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

// Secret is the input to Map: where a secret lives and its current value.
type Secret struct {
	Path  string
	Key   string
	Value string
}

// Map derives a variable for every secret, sorted by name, and applies the
// two lists that stand between a key and the environment of a process.
//
// A name that is not a valid variable name, or that would change how the
// command loads code (PATH, LD_PRELOAD and the rest of loaderNames), is an
// error: a server, or a future second writer, must not be able to plant one
// in a folder someone else pulls. A name that belongs to the session (HOME,
// USER, TERM and the rest of sessionNames) is dropped instead and returned
// in dropped for the caller to warn about, since it would only break the
// process, not compromise it.
//
// paths are the --path values in the order they were given. When two
// secrets want one name, the one under the later path wins and the other is
// returned in shadowed for the caller to warn about; two under the same
// path (two folders reached with -r) are an error rather than a coin toss,
// as is a key that leaves no name at all.
func Map(secrets []Secret, paths []string) (vars, dropped []Var, shadowed []Shadowed, err error) {
	type claim struct {
		v    Var
		rank int
	}
	byName := make(map[string]claim, len(secrets))
	var problems []string
	for _, s := range secrets {
		name := Name(s.Key)
		v := Var{Path: s.Path, Key: s.Key, Name: name, Value: s.Value}
		switch {
		case name == "":
			problems = append(problems, fmt.Sprintf("%s leaves no variable name", v.Address()))
			continue
		case !validName(name):
			problems = append(problems, fmt.Sprintf("%s becomes %q, which is not a valid variable name", v.Address(), name))
			continue
		case isLoaderName(name):
			problems = append(problems, fmt.Sprintf("%s becomes %s, which would change how the command loads code", v.Address(), name))
			continue
		case isSessionName(name):
			dropped = append(dropped, v)
			continue
		}
		rank := pathRank(paths, s.Path)
		held, taken := byName[name]
		switch {
		case !taken:
			byName[name] = claim{v: v, rank: rank}
		case rank > held.rank:
			shadowed = append(shadowed, Shadowed{Var: held.v, By: v})
			byName[name] = claim{v: v, rank: rank}
		case rank < held.rank:
			shadowed = append(shadowed, Shadowed{Var: v, By: held.v})
		default:
			a, b := held.v.Address(), v.Address()
			if b < a {
				a, b = b, a
			}
			problems = append(problems, fmt.Sprintf("%s and %s both become %s", a, b, name))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, nil, nil, errors.New("cannot map secrets to environment variables: " + strings.Join(problems, "; ") + " (rename the secret, or choose paths that keep the names apart)")
	}
	vars = make([]Var, 0, len(byName))
	for _, c := range byName {
		vars = append(vars, c.v)
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	sort.Slice(dropped, func(i, j int) bool { return dropped[i].Name < dropped[j].Name })
	sort.Slice(shadowed, func(i, j int) bool { return shadowed[i].Var.Address() < shadowed[j].Var.Address() })
	return vars, dropped, shadowed, nil
}

// pathRank is the position of the last --path that covers dir, or -1 when
// none does. It is the tie-break for a name two secrets both want.
func pathRank(paths []string, dir string) int {
	rank := -1
	for i, p := range paths {
		if covers(p, dir) {
			rank = i
		}
	}
	return rank
}

// covers reports whether the folder p was asked for contains dir.
func covers(p, dir string) bool {
	if p == "" || p == "/" {
		return true
	}
	p = strings.TrimSuffix(p, "/")
	return dir == p || strings.HasPrefix(dir, p+"/")
}

// validName reports whether name is a portable variable name,
// [A-Za-z_][A-Za-z0-9_]*, the only kind a shell can export and every file
// format can carry unquoted. Name maps / . and - to _, so with the server's
// default key policy this always holds; a relaxed policy or a hostile
// server can send anything, which is why the check is here and not there.
func validName(name string) bool {
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c == '_', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return name != ""
}

// loaderNames and loaderPrefixes are the variables that make a program
// load code it did not ask for or run commands it was not given: the
// dynamic loader, the shell's start-up hooks and word splitting, and the
// option variables of common interpreters. A secret with one of these
// names is refused, never injected.
var loaderNames = map[string]bool{
	"PATH": true, "IFS": true, "ENV": true, "BASH_ENV": true, "ZDOTDIR": true, "CDPATH": true,
	"PROMPT_COMMAND": true, "PS4": true, "SHELLOPTS": true, "BASHOPTS": true,
	"GCONV_PATH": true, "GLIBC_TUNABLES": true, "LOCPATH": true, "NLSPATH": true,
	"PERL5OPT": true, "PERL5LIB": true, "PERLLIB": true,
	"PYTHONPATH": true, "PYTHONSTARTUP": true, "PYTHONHOME": true,
	"NODE_OPTIONS": true, "NODE_PATH": true,
	"RUBYOPT": true, "RUBYLIB": true,
	"JAVA_TOOL_OPTIONS": true, "_JAVA_OPTIONS": true, "JDK_JAVA_OPTIONS": true, "CLASSPATH": true,
	"GODEBUG": true, "GOFLAGS": true,
}

var loaderPrefixes = []string{"LD_", "DYLD_"}

func isLoaderName(name string) bool {
	if loaderNames[name] {
		return true
	}
	for _, p := range loaderPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// sessionNames and sessionPrefixes describe the session a command runs in
// rather than configure it: where home is, who the user is, what the
// terminal can do. Overriding them with a secret is a mistake, not an
// attack, so such a secret is dropped with a warning and the rest are
// injected.
var sessionNames = map[string]bool{
	"HOME": true, "USER": true, "LOGNAME": true, "SHELL": true, "PWD": true, "OLDPWD": true,
	"TERM": true, "TERMINFO": true, "PS1": true, "PS2": true, "EDITOR": true, "VISUAL": true,
	"MAIL": true, "XAUTHORITY": true, "DISPLAY": true, "LANG": true,
}

var sessionPrefixes = []string{"XDG_", "LC_"}

func isSessionName(name string) bool {
	if sessionNames[name] {
		return true
	}
	for _, p := range sessionPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// Environ returns base with vars added, replacing any entry of the same
// name, in the KEY=value form the OS expects.
func Environ(base []string, vars []Var) []string {
	names := make(map[string]bool, len(vars))
	for _, v := range vars {
		names[v.Name] = true
	}
	env := make([]string, 0, len(base)+len(vars))
	for _, kv := range base {
		if name, _, _ := strings.Cut(kv, "="); !names[name] {
			env = append(env, kv)
		}
	}
	for _, v := range vars {
		env = append(env, v.Name+"="+v.Value)
	}
	return env
}

// Formats lists the supported output formats.
var Formats = []string{"dotenv", "json", "yaml", "ini", "shell"}

// Write renders vars in format to w.
func Write(w io.Writer, format string, vars []Var) error {
	switch format {
	case "dotenv":
		return writeLines(w, vars, func(v Var) string { return v.Name + "=" + dotenvValue(v.Value) })
	case "shell":
		return writeLines(w, vars, func(v Var) string { return "export " + v.Name + "=" + shellQuote(v.Value) })
	case "ini":
		return writeLines(w, vars, func(v Var) string { return v.Name + " = " + iniValue(v.Value) })
	case "yaml":
		if len(vars) == 0 {
			_, err := io.WriteString(w, "{}\n")
			return err
		}
		return writeLines(w, vars, func(v Var) string { return v.Name + ": " + jsonString(v.Value) })
	case "json":
		m := make(map[string]string, len(vars))
		for _, v := range vars {
			m[v.Name] = v.Value
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(m)
	}
	return fmt.Errorf("unknown format %q; use one of %s", format, strings.Join(Formats, ", "))
}

func writeLines(w io.Writer, vars []Var, line func(Var) string) error {
	var b strings.Builder
	for _, v := range vars {
		b.WriteString(line(v))
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// dotenvValue quotes a value for a dotenv file the way docker compose and
// dotenv libraries read it. Plain values stay bare; anything else is single
// quoted, which every reader takes literally, unless it contains a single
// quote or a line break, when it is double quoted with escapes.
func dotenvValue(v string) string {
	if v != "" && strings.Trim(v, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:@+,-") == "" {
		return v
	}
	if !strings.ContainsAny(v, "'\n\r") {
		return "'" + v + "'"
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(v) + `"`
}

// shellQuote makes v safe for eval in sh: single quotes, with embedded
// single quotes spliced in as '\”.
func shellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

// iniValue writes a value bare unless it needs quoting to survive an ini
// reader: surrounding whitespace, comment characters, quotes, line breaks.
func iniValue(v string) string {
	if v == "" || strings.ContainsAny(v, "\n\r\";#") || strings.TrimSpace(v) != v {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(v) + `"`
	}
	return v
}

// jsonString is v as a JSON string literal, which is also a valid YAML
// double-quoted scalar, so every value reads back exactly.
func jsonString(v string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}
