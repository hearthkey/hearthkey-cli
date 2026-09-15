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
	// Key is the secret's key, kept for error messages.
	Key   string
	Name  string
	Value string
}

// Name maps a secret key to an environment variable name: the longest of
// prefixes that matches is stripped, then every remaining / . and - becomes
// _, and a leading digit gets a _ in front. jellyfin/DB_PASSWORD with prefix
// jellyfin/ is DB_PASSWORD; without a prefix it is jellyfin_DB_PASSWORD.
func Name(key string, prefixes []string) string {
	rest := key
	best := ""
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(key, p) && len(p) > len(best) {
			best = p
		}
	}
	rest = strings.TrimPrefix(rest, best)
	name := strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(rest)
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

// Secret is the input to Map: a key and its current value.
type Secret struct {
	Key   string
	Value string
}

// Map derives a variable for every secret, sorted by name, and applies the
// two lists that stand between a key and the environment of a process.
//
// A name that is not a valid variable name, or that would change how the
// command loads code (PATH, LD_PRELOAD and the rest of loaderNames), is an
// error: a server, or a future second writer, must not be able to plant one
// under a prefix someone else pulls. A name that belongs to the session
// (HOME, USER, TERM and the rest of sessionNames) is dropped instead and
// returned in dropped for the caller to warn about, since it would only
// break the process, not compromise it. Two keys that map to the same name
// (jellyfin/TZ and shared/TZ under both prefixes) are an error rather than
// a silent overwrite, as is a key that becomes empty.
func Map(secrets []Secret, prefixes []string) (vars, dropped []Var, err error) {
	vars = make([]Var, 0, len(secrets))
	byName := make(map[string]string, len(secrets))
	var problems []string
	for _, s := range secrets {
		name := Name(s.Key, prefixes)
		switch {
		case name == "":
			problems = append(problems, fmt.Sprintf("%s leaves no variable name after stripping its prefix", s.Key))
			continue
		case !validName(name):
			problems = append(problems, fmt.Sprintf("%s becomes %q, which is not a valid variable name", s.Key, name))
			continue
		case isLoaderName(name):
			problems = append(problems, fmt.Sprintf("%s becomes %s, which would change how the command loads code", s.Key, name))
			continue
		case isSessionName(name):
			dropped = append(dropped, Var{Key: s.Key, Name: name, Value: s.Value})
			continue
		}
		if other, dup := byName[name]; dup {
			problems = append(problems, fmt.Sprintf("%s and %s both become %s", other, s.Key, name))
			continue
		}
		byName[name] = s.Key
		vars = append(vars, Var{Key: s.Key, Name: name, Value: s.Value})
	}
	if len(problems) > 0 {
		return nil, nil, errors.New("cannot map secrets to environment variables: " + strings.Join(problems, "; ") + " (rename the secret, or choose prefixes that keep the names apart)")
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	sort.Slice(dropped, func(i, j int) bool { return dropped[i].Name < dropped[j].Name })
	return vars, dropped, nil
}

// validName reports whether name is a portable variable name,
// [A-Za-z_][A-Za-z0-9_]*, the only kind a shell can export and every file
// format can carry unquoted. Name maps / . and - to _, so with the server's
// default key policy this always holds; a relaxed policy or a hostile
// server can send anything.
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
