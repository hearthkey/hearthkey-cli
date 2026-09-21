package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// fakeTerminal stands in for the terminal the two-step commands need: the
// check that there is one, the code prompt and the yes/no offer are package
// variables for exactly this reason (as stepUpPrompt and runEditor are).
type fakeTerminal struct {
	codes  []string // answers for askForCode, in order
	titles []string // what askForCode was asked
	yes    bool     // the answer every askYesNo gets
	asked  []string // what askYesNo was asked
}

func useTerminal(t *testing.T, ft *fakeTerminal) {
	t.Helper()
	oldInteractive, oldCode, oldYesNo := interactive, askForCode, askYesNo
	t.Cleanup(func() { interactive, askForCode, askYesNo = oldInteractive, oldCode, oldYesNo })
	interactive = func() bool { return true }
	askForCode = func(title string) (string, error) {
		ft.titles = append(ft.titles, title)
		if len(ft.codes) == 0 {
			return "", errors.New("the fake terminal has no code left to give")
		}
		code := ft.codes[0]
		ft.codes = ft.codes[1:]
		return code, nil
	}
	askYesNo = func(title string) (bool, error) {
		ft.asked = append(ft.asked, title)
		return ft.yes, nil
	}
}

func TestAccountMFAStatus(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "", "account", "mfa", "status")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	for _, want := range []string{"2-step", "off", "authenticator app", "not set", "passkeys", "none", "recovery codes", "8 left"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status lacks %q:\n%s", want, out)
		}
	}

	st.totp, st.requiredByPolicy = true, true
	st.totpLastUsedAt = "2026-09-20T11:58:00.000Z"
	st.setPasskeys(
		map[string]any{"id": "c2a9f01b-0000-0000-0000-000000000001", "name": "ThinkPad", "synced": false,
			"createdAt": "2026-09-12T09:00:00.000Z", "lastUsedAt": nil},
	)
	out, err = run(t, "", "account", "mfa")
	if err != nil {
		t.Fatalf("mfa: %v\n%s", err, out)
	}
	for _, want := range []string{"on", "yes, by this instance", "added 2026-09-12", "last used", "1 passkey: ThinkPad"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status lacks %q:\n%s", want, out)
		}
	}

	// A server that cannot register passkeys at all says so rather than
	// leaving the row looking like a choice not taken.
	st.setPasskeys()
	st.passkeysAvailable = false
	if out, err = run(t, "", "account", "mfa"); err != nil || !strings.Contains(out, "this server cannot register passkeys") {
		t.Fatalf("no passkey support: %v\n%s", err, out)
	}

	// JSON is the response body, untouched.
	out, err = run(t, "", "account", "mfa", "status", "-o", "json")
	if err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["enabled"] != true || got["recoveryCodesRemaining"] != float64(8) {
		t.Fatalf("json: %v", got)
	}
}

func TestAccountMFATOTPEnable(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	// Off a terminal it refuses before asking the server for a secret.
	if _, err := run(t, "", "account", "mfa", "totp", "enable"); err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Fatalf("no terminal: %v", err)
	}
	if len(st.calls) != 0 {
		t.Fatalf("the server was asked for a secret anyway: %v", st.calls)
	}

	ft := &fakeTerminal{codes: []string{"492031"}, yes: true}
	useTerminal(t, ft)
	out, err := run(t, "", "account", "mfa", "totp", "enable")
	if err != nil {
		t.Fatalf("enable: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Scan this with your authenticator app",
		"█", // the QR code itself
		"JBSW Y3DP EHPK 3PXP 6QTM 2ZLA 7RNC VX4E", // the key, in groups of four
		"Hearthkey (erik@example.com)",
		"authenticator app enabled",
		"These are your recovery codes",
		"f7k2-m9qx-c4vd-8rtp", "c7mq-8rpz-j2vt-5bwe",
		"wrote hearthkey-recovery-codes.txt (mode 0600)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("enable output lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "They will not be shown again") {
		t.Fatalf("no reminder that the codes are shown once:\n%s", out)
	}
	if ft.titles[0] != "Code from the app" {
		t.Fatalf("code prompt %q", ft.titles[0])
	}
	want := []string{"POST /account/mfa/totp", "POST /account/mfa/totp:confirm 492031"}
	if strings.Join(st.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %v", st.calls)
	}
	if !st.totp {
		t.Fatal("the app was not turned on")
	}

	// The file the offer wrote holds the codes, one per line, mode 0600.
	data, err := os.ReadFile(recoveryCodesFile) //nolint:gosec // the file the test just wrote
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.TrimRight(string(data), "\n"), "\n"); len(got) != 10 || got[0] != sampleRecoveryCodes[0] {
		t.Fatalf("file contents %q", data)
	}
	info, err := os.Stat(recoveryCodesFile)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v %v", info.Mode(), err)
	}

	// A wrong code fails the confirmation and changes nothing.
	st.totp, st.calls = false, nil
	ft.codes = []string{"000000"}
	if _, err := run(t, "", "account", "mfa", "totp", "enable"); err == nil || !strings.Contains(err.Error(), "mfa_code_invalid") {
		t.Fatalf("wrong code: %v", err)
	}
	if st.totp {
		t.Fatal("a wrong code turned the app on")
	}
}

// --no-qr prints the key and the URI to type in, and draws nothing.
func TestAccountMFATOTPEnableWithoutQR(t *testing.T) {
	srv, _ := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	ft := &fakeTerminal{codes: []string{"492031"}}
	useTerminal(t, ft)

	out, err := run(t, "", "account", "mfa", "totp", "enable", "--no-qr")
	if err != nil {
		t.Fatalf("enable: %v\n%s", err, out)
	}
	if strings.ContainsAny(out, "█▀▄") {
		t.Fatalf("--no-qr drew a QR code:\n%s", out)
	}
	if !strings.Contains(out, otpauthURI) || !strings.Contains(out, "JBSW Y3DP") {
		t.Fatalf("--no-qr output:\n%s", out)
	}
	// Declining the file offer leaves nothing behind.
	if _, err := os.Stat(recoveryCodesFile); !os.IsNotExist(err) {
		t.Fatalf("a file was written without being asked for: %v", err)
	}
	if len(ft.asked) != 1 || !strings.Contains(ft.asked[0], recoveryCodesFile) {
		t.Fatalf("the file offer was not made: %v", ft.asked)
	}
}

// With -o json both response bodies are printed and nothing else, so a
// script can read the secret and then the codes.
func TestAccountMFATOTPEnableJSON(t *testing.T) {
	srv, _ := accountServer(t)
	isolate(t)
	// The token goes straight into the store, so the one-off notice about
	// moving it out of the config file cannot land among the JSON.
	loginAs(t, srv.URL, "tok-1")
	useTerminal(t, &fakeTerminal{codes: []string{"492031"}, yes: true})

	out, err := run(t, "", "account", "mfa", "totp", "enable", "-o", "json")
	if err != nil {
		t.Fatalf("enable: %v\n%s", err, out)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var setup, confirmed map[string]any
	if err := dec.Decode(&setup); err != nil {
		t.Fatalf("first document: %v\n%s", err, out)
	}
	if err := dec.Decode(&confirmed); err != nil {
		t.Fatalf("second document: %v\n%s", err, out)
	}
	if setup["secret"] != totpSecret || setup["otpauthUri"] != otpauthURI {
		t.Fatalf("setup body %v", setup)
	}
	codes, _ := confirmed["recoveryCodes"].([]any)
	if len(codes) != 10 || codes[0] != sampleRecoveryCodes[0] {
		t.Fatalf("recovery codes %v", confirmed)
	}
	// Nothing was written: the codes are in the output a script captured.
	if _, err := os.Stat(recoveryCodesFile); !os.IsNotExist(err) {
		t.Fatalf("json mode wrote a file: %v", err)
	}
}

func TestAccountMFATOTPDisable(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	st.totp = true

	// Off a terminal and without --yes it refuses rather than guessing.
	if _, err := run(t, "", "account", "mfa", "totp", "disable"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("no confirmation: %v", err)
	}
	if len(st.calls) != 0 {
		t.Fatalf("the server was called anyway: %v", st.calls)
	}

	out, err := run(t, "", "account", "mfa", "totp", "disable", "-y")
	if err != nil || !strings.Contains(out, "removed the authenticator app") {
		t.Fatalf("disable: %v\n%s", err, out)
	}
	if st.totp {
		t.Fatal("the app is still on")
	}

	// The last second step on an instance that requires one is refused,
	// with what to do about it.
	st.totp, st.mfaRequiredByPolicy = true, true
	_, err = run(t, "", "account", "mfa", "totp", "disable", "-y")
	if err == nil || !strings.Contains(err.Error(), "mfa_required_by_policy") || !strings.Contains(err.Error(), "Register a passkey in the web UI") {
		t.Fatalf("required by policy: %v", err)
	}

	// The step-up challenge is answered once and the request retried.
	st.mfaRequiredByPolicy = false
	orig := stepUpPrompt
	t.Cleanup(func() { stepUpPrompt = orig })
	asked := 0
	stepUpPrompt = func(*api.Error) (api.StepUpRequest, error) {
		asked++
		return api.StepUpRequest{Password: "password1", Code: "492931"}, nil
	}
	st.stepUpNeeded = true
	out, err = run(t, "", "account", "mfa", "totp", "disable", "-y")
	if err != nil || !strings.Contains(out, "removed the authenticator app") {
		t.Fatalf("step-up retry: %v\n%s", err, out)
	}
	if asked != 1 || st.totp {
		t.Fatalf("asked %d times, totp %v", asked, st.totp)
	}
}

func TestAccountMFARecoveryCodesRegenerate(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	st.totp, st.recoveryCodesRemaining = true, 2

	if _, err := run(t, "", "account", "mfa", "recovery-codes", "regenerate"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("no confirmation: %v", err)
	}

	// Off a terminal the codes are still printed; only the file offer,
	// which needs an answer, is left out.
	out, err := run(t, "", "account", "mfa", "recovery-code", "regenerate", "-y")
	if err != nil {
		t.Fatalf("regenerate: %v\n%s", err, out)
	}
	for _, want := range []string{"issued 10 new recovery codes", "f7k2-m9qx-c4vd-8rtp", "c7mq-8rpz-j2vt-5bwe", "They will not be shown again"} {
		if !strings.Contains(out, want) {
			t.Fatalf("regenerate output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(recoveryCodesFile); !os.IsNotExist(err) {
		t.Fatalf("a file was written with no terminal to ask on: %v", err)
	}
	if st.recoveryCodesRemaining != 10 {
		t.Fatalf("codes remaining %d", st.recoveryCodesRemaining)
	}

	// On a terminal, the offer writes the file, and an existing one is only
	// replaced when that is asked too.
	if err := writeFile(recoveryCodesFile, "older codes\n"); err != nil {
		t.Fatal(err)
	}
	ft := &fakeTerminal{yes: false}
	useTerminal(t, ft)
	if out, err = run(t, "", "account", "mfa", "recovery-codes", "regenerate", "-y"); err != nil {
		t.Fatalf("regenerate: %v\n%s", err, out)
	}
	data, err := os.ReadFile(recoveryCodesFile) //nolint:gosec // the file the test wrote
	if err != nil || string(data) != "older codes\n" {
		t.Fatalf("declining the offer replaced the file: %q %v", data, err)
	}

	ft.yes = true
	if out, err = run(t, "", "account", "mfa", "recovery-codes", "regenerate", "-y"); err != nil {
		t.Fatalf("regenerate: %v\n%s", err, out)
	}
	if len(ft.asked) != 3 || !strings.Contains(ft.asked[2], "already exists") {
		t.Fatalf("the replace question was not asked: %v", ft.asked)
	}
	data, err = os.ReadFile(recoveryCodesFile) //nolint:gosec // the file the test wrote
	if err != nil || !strings.HasPrefix(string(data), sampleRecoveryCodes[0]) {
		t.Fatalf("file after replacing: %q %v", data, err)
	}
}
