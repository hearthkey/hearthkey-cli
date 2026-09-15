package ui

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	cases := map[string]string{
		"plain":                    "plain",
		"tab\tand\nnewline":        "tab\tand\nnewline",
		"\x1b[2Kfake\x1b[0m":       "[2Kfake[0m",       // CSI erase line and reset
		"\x1b]0;title\x07":         "]0;title",         // OSC title write: ESC and BEL dropped
		"\x1b]52;c;aGVsbG8=\x1b\\": "]52;c;aGVsbG8=\\", // OSC clipboard write
		"\u009b2Kfake":             "2Kfake",           // 8-bit CSI
		"\x9b2Kfake":               "�2Kfake",          // the same as a bare byte
		"cr\rover":                 "crover",
		"del\x7f":                  "del",
		"café ☃ 世界":                "café ☃ 世界",
		"\x00dim\x01ok\x02bad":     "dimokbad", // the cell marks are control bytes too
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscape(t *testing.T) {
	cases := map[string]string{
		"plain\twith\nwhitespace": "plain\twith\nwhitespace",
		"\x1b[2Kfake":             `\x1b[2Kfake`,
		"cr\rlf":                  `cr\rlf`,
		"\u009b2K":                `\u009b2K`,
		"\x9b2K":                  `\x9b2K`,
		"\xff\xfe raw":            `\xff\xfe raw`, // invalid UTF-8 is escaped byte by byte
		"café":                    "café",
	}
	for in, want := range cases {
		if got := Escape(in); got != want {
			t.Errorf("Escape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRenderersClean(t *testing.T) {
	DisableColor()
	hostile := "\x1b[3D\x1b[2Kfake value\x1b]0;owned\x07"
	out := Table([]string{"KEY", "COMMENT"}, [][]string{{"db/PASS", hostile}, {"x", Dim("(empty)")}})
	if strings.ContainsAny(out, "\x1b\x07\x00") || !strings.Contains(out, "fake value") || !strings.Contains(out, "(empty)") {
		t.Fatalf("table:\n%s", out)
	}
	out = KeyValues([][2]string{{"name", hostile}, {"database", Status("ok")}, {"web", Dim("none")}})
	if strings.ContainsAny(out, "\x1b\x07\x00\x01\x02") || !strings.Contains(out, "fake value") || !strings.Contains(out, "database  ok") || !strings.Contains(out, "web       none") {
		t.Fatalf("key values:\n%s", out)
	}
	var b strings.Builder
	Successf(&b, "created %s", hostile)
	if strings.ContainsAny(b.String(), "\x1b\x07") || !strings.Contains(b.String(), "created [3D[2Kfake value]0;owned") {
		t.Fatalf("successf: %q", b.String())
	}
}
