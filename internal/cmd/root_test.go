package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStatusJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "hearthkey", "version": "1.2.3", "database": "ok"})
	}))
	defer srv.Close()
	t.Setenv("HEARTHKEY_CONFIG", t.TempDir()+"/config.json")

	var out bytes.Buffer
	root := New()
	root.SetOut(&out)
	root.SetArgs([]string{"status", "--server", srv.URL, "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if got["version"] != "1.2.3" || got["database"] != "ok" {
		t.Fatalf("unexpected output %v", got)
	}
}

func TestConfigSetAndShow(t *testing.T) {
	t.Setenv("HEARTHKEY_CONFIG", t.TempDir()+"/config.json")
	t.Setenv("HEARTHKEY_SERVER", "")

	root := New()
	root.SetOut(&bytes.Buffer{})
	root.SetArgs([]string{"config", "set", "server", "https://vault.example"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	root = New()
	root.SetOut(&out)
	root.SetArgs([]string{"config", "show", "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["server"] != "https://vault.example" {
		t.Fatalf("server = %q", got["server"])
	}
}
