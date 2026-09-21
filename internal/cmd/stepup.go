package cmd

import (
	"context"
	"errors"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// stepUpRequired reports whether err is the server asking the caller to
// reconfirm who it is before it will continue (section 06 of the design:
// password, email and the MFA and passkey commands it protects).
func stepUpRequired(err error) (*api.Error, bool) {
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Code == api.ErrStepUpRequired {
		return apiErr, true
	}
	return nil, false
}

// stepUpPrompt gets what a step_up_required challenge asks for: a huh form
// on a terminal, swappable so a test can drive the retry without one, the
// way isLoopback and execve are swapped for what a test cannot otherwise
// reach.
var stepUpPrompt = func(apiErr *api.Error) (api.StepUpRequest, error) {
	if !stepUpHasPassword(apiErr) {
		return api.StepUpRequest{}, errors.New("this account can only step up with a passkey; use the web UI")
	}
	if !interactive() {
		return api.StepUpRequest{}, errors.New("no terminal to confirm your identity on; use the web UI")
	}
	totpRequired, _ := apiErr.Params["totpRequired"].(bool)
	var password, code string
	fields := []huh.Field{
		huh.NewInput().Title("Current password").EchoMode(huh.EchoModePassword).Value(&password).Validate(notBlank("password")),
	}
	if totpRequired {
		fields = append(fields, huh.NewInput().Title("Authenticator code").Value(&code).Validate(notBlank("code")))
	}
	if err := huh.NewForm(huh.NewGroup(fields...)).Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return api.StepUpRequest{}, errors.New("cancelled")
		}
		return api.StepUpRequest{}, err
	}
	req := api.StepUpRequest{Password: password}
	if totpRequired {
		req.Code = code
	}
	return req, nil
}

// stepUpHasPassword reports whether a password can satisfy the challenge.
// An account with only passkeys cannot step up from here: this CLI has no
// WebAuthn ceremony, so it says to use the web UI instead of prompting for
// something it cannot answer.
func stepUpHasPassword(apiErr *api.Error) bool {
	methods, _ := apiErr.Params["methods"].([]any)
	for _, m := range methods {
		if s, _ := m.(string); s == "password" {
			return true
		}
	}
	return false
}

// stepUp satisfies a step_up_required challenge so the command that hit it
// can retry once. It lasts ten minutes on the server (D06), so a run of
// commands close together asks at most once.
func stepUp(ctx context.Context, client *api.Client, apiErr *api.Error) error {
	req, err := stepUpPrompt(apiErr)
	if err != nil {
		return err
	}
	return client.StepUp(ctx, req)
}

// withStepUp runs a request that the server may refuse with
// step_up_required, answers the challenge once and runs it again. Every
// write to the account's second steps goes through it, since section 06
// protects them all.
func withStepUp(cmd *cobra.Command, client *api.Client, call func() error) error {
	err := call()
	if apiErr, ok := stepUpRequired(err); ok {
		if serr := stepUp(cmd.Context(), client, apiErr); serr != nil {
			return serr
		}
		err = call()
	}
	return err
}
