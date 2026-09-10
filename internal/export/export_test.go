package export

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestName(t *testing.T) {
	cases := []struct {
		key      string
		prefixes []string
		want     string
	}{
		{"jellyfin/DB_PASSWORD", []string{"jellyfin/"}, "DB_PASSWORD"},
		{"jellyfin/DB_PASSWORD", nil, "jellyfin_DB_PASSWORD"},
		{"shared/TZ", []string{"jellyfin/", "shared/"}, "TZ"},
		{"a/b/c.d-e", []string{"a/"}, "b_c_d_e"},
		{"a/b/c", []string{"a/", "a/b/"}, "c"},
		{"jellyfin/1ST", []string{"jellyfin/"}, "_1ST"},
		{"jellyfin", []string{"jellyfin"}, ""},
		{"other/X", []string{"jellyfin/"}, "other_X"},
	}
	for _, tc := range cases {
		if got := Name(tc.key, tc.prefixes); got != tc.want {
			t.Errorf("Name(%q, %v) = %q, want %q", tc.key, tc.prefixes, got, tc.want)
		}
	}
}

func TestMap(t *testing.T) {
	vars, err := Map([]Secret{{"shared/TZ", "UTC"}, {"jellyfin/DB_PASSWORD", "x"}, {"jellyfin/API_KEY", "y"}}, []string{"jellyfin/", "shared/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vars) != 3 || vars[0].Name != "API_KEY" || vars[1].Name != "DB_PASSWORD" || vars[2].Name != "TZ" || vars[2].Key != "shared/TZ" {
		t.Fatalf("vars %+v", vars)
	}
	_, err = Map([]Secret{{"jellyfin/TZ", "a"}, {"shared/TZ", "b"}}, []string{"jellyfin/", "shared/"})
	if err == nil || !strings.Contains(err.Error(), "jellyfin/TZ and shared/TZ both become TZ") {
		t.Fatalf("collision: %v", err)
	}
	_, err = Map([]Secret{{"jellyfin", "a"}}, []string{"jellyfin"})
	if err == nil || !strings.Contains(err.Error(), "no variable name") {
		t.Fatalf("empty name: %v", err)
	}
}

func TestEnviron(t *testing.T) {
	env := Environ([]string{"PATH=/bin", "TZ=old", "HOME=/root"}, []Var{{Name: "TZ", Value: "UTC"}, {Name: "DB", Value: "x"}})
	if strings.Join(env, " ") != "PATH=/bin HOME=/root TZ=UTC DB=x" {
		t.Fatalf("env %v", env)
	}
}

func TestWrite(t *testing.T) {
	vars := []Var{
		{Name: "PLAIN", Value: "hunter2"},
		{Name: "SPACED", Value: "two words #1"},
		{Name: "QUOTE", Value: `it's "quoted"`},
		{Name: "MULTI", Value: "line1\nline2"},
		{Name: "EMPTY", Value: ""},
		{Name: "DOLLAR", Value: "$HOME"},
	}
	want := map[string]string{
		"dotenv": "PLAIN=hunter2\nSPACED='two words #1'\nQUOTE=\"it's \\\"quoted\\\"\"\nMULTI=\"line1\\nline2\"\nEMPTY=''\nDOLLAR='$HOME'\n",
		"shell":  "export PLAIN='hunter2'\nexport SPACED='two words #1'\nexport QUOTE='it'\\''s \"quoted\"'\nexport MULTI='line1\nline2'\nexport EMPTY=''\nexport DOLLAR='$HOME'\n",
		"ini":    "PLAIN = hunter2\nSPACED = \"two words #1\"\nQUOTE = \"it's \\\"quoted\\\"\"\nMULTI = \"line1\\nline2\"\nEMPTY = \"\"\nDOLLAR = $HOME\n",
		"yaml":   "PLAIN: \"hunter2\"\nSPACED: \"two words #1\"\nQUOTE: \"it's \\\"quoted\\\"\"\nMULTI: \"line1\\nline2\"\nEMPTY: \"\"\nDOLLAR: \"$HOME\"\n",
	}
	for format, w := range want {
		var buf bytes.Buffer
		if err := Write(&buf, format, vars); err != nil {
			t.Fatal(err)
		}
		if buf.String() != w {
			t.Errorf("%s:\n got %q\nwant %q", format, buf.String(), w)
		}
	}
	var buf bytes.Buffer
	if err := Write(&buf, "json", vars); err != nil {
		t.Fatal(err)
	}
	var back map[string]string
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil || len(back) != 6 || back["MULTI"] != "line1\nline2" || back["QUOTE"] != `it's "quoted"` {
		t.Fatalf("json round trip: %v %s", err, buf.String())
	}
	if err := Write(&buf, "toml", nil); err == nil || !strings.Contains(err.Error(), "unknown format") {
		t.Fatalf("unknown format: %v", err)
	}
	buf.Reset()
	_ = Write(&buf, "yaml", nil)
	if buf.String() != "{}\n" {
		t.Fatalf("empty yaml %q", buf.String())
	}
}
