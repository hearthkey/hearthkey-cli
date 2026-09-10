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

// Map derives a variable for every secret, sorted by name. Two keys that
// map to the same name (jellyfin/TZ and shared/TZ under both prefixes) are
// an error rather than a silent overwrite, as is a key that becomes empty.
func Map(secrets []Secret, prefixes []string) ([]Var, error) {
	vars := make([]Var, 0, len(secrets))
	byName := make(map[string]string, len(secrets))
	var problems []string
	for _, s := range secrets {
		name := Name(s.Key, prefixes)
		if name == "" {
			problems = append(problems, fmt.Sprintf("%s leaves no variable name after stripping its prefix", s.Key))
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
		return nil, errors.New("cannot map secrets to environment variables: " + strings.Join(problems, "; ") + " (choose prefixes that keep the names apart)")
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	return vars, nil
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
