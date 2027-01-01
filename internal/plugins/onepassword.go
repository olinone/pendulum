package plugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	onePasswordPluginID = "1password"
	opReadTimeout       = 15 * time.Second
	opStatusTimeout     = 5 * time.Second
)

type cmdRunner func(ctx context.Context, name string, args ...string) (string, error)

func defaultCmdRunner(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	configureCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return string(out), nil
}

// OnePasswordPlugin is the built-in 1Password CLI plugin providing {[op:Vault/Item/field]}.
type OnePasswordPlugin struct {
	lookPath func(file string) (string, error)
	runCmd   cmdRunner
}

func defaultFindOP(file string) (string, error) {
	if p, err := exec.LookPath(file); err == nil {
		return p, nil
	}
	if runtime.GOOS != "windows" {
		for _, candidate := range []string{"/opt/homebrew/bin/op", "/usr/local/bin/op", "/usr/bin/op"} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

// NewOnePasswordPlugin creates the built-in 1Password CLI plugin.
func NewOnePasswordPlugin() *OnePasswordPlugin {
	return &OnePasswordPlugin{
		lookPath: defaultFindOP,
		runCmd:   defaultCmdRunner,
	}
}

func (p *OnePasswordPlugin) Manifest() Manifest {
	return Manifest{
		ID:          onePasswordPluginID,
		Name:        "1Password",
		Version:     "1.0.0",
		Description: "Fetch secrets on demand from 1Password via the op CLI.",
		Builtin:     true,
		Helpers: []HelperSpec{
			{
				Name:         "op",
				ArgsHint:     ":Vault/Item/field",
				RequiresArgs: true,
				Description:  "Read a secret reference from 1Password (supports Vault/Item/field or op://Vault/Item/field)",
				External:     true,
				Secret:       true,
			},
		},
		SettingsSchema: []SettingField{
			{
				Key:         "cacheTtlSeconds",
				Label:       "Cache duration",
				Type:        "select",
				Default:     300,
				Description: "Keep resolved secrets in memory to avoid repeated biometric prompts. Always cleared when workspace locks.",
				Options: []SettingOption{
					{Label: "No cache (always fetch)", Value: 0},
					{Label: "1 minute", Value: 60},
					{Label: "5 minutes", Value: 300},
					{Label: "15 minutes", Value: 900},
				},
			},
			{
				Key:         "account",
				Label:       "Account (optional)",
				Type:        "string",
				Default:     "",
				Placeholder: "my.1password.com",
				Description: "Optional 1Password account shorthand or URL passed via --account.",
			},
		},
	}
}

func (p *OnePasswordPlugin) Status(ctx context.Context, _ map[string]any) Status {
	opBin, err := p.lookPath("op")
	if err != nil {
		return Status{
			Available: false,
			Message:   "1Password CLI (op) not found on PATH",
		}
	}
	cctx, cancel := context.WithTimeout(ctx, opStatusTimeout)
	defer cancel()
	out, err := p.runCmd(cctx, opBin, "--version")
	if err != nil {
		return Status{
			Available: false,
			Message:   fmt.Sprintf("op CLI error: %s", err.Error()),
		}
	}
	ver := strings.TrimSpace(out)
	return Status{
		Available: true,
		Version:   ver,
		Message:   "op " + ver,
	}
}

func (p *OnePasswordPlugin) EvalHelper(ctx context.Context, helperName, rawArgs string, cfg map[string]any) (HelperResult, error) {
	if helperName != "op" {
		return HelperResult{}, fmt.Errorf("unknown 1Password helper %q", helperName)
	}
	ref, err := normalizeOPRef(rawArgs)
	if err != nil {
		return HelperResult{}, err
	}
	opBin, err := p.lookPath("op")
	if err != nil {
		return HelperResult{}, errors.New("1Password CLI (op) is not installed or not on PATH")
	}

	args := []string{"read", "--no-newline"}
	if acct := strings.TrimSpace(stringConfig(cfg, "account")); acct != "" {
		args = append(args, "--account", acct)
	}
	args = append(args, ref)

	cctx, cancel := context.WithTimeout(ctx, opReadTimeout)
	defer cancel()
	val, err := p.runCmd(cctx, opBin, args...)
	if err != nil {
		return HelperResult{}, fmt.Errorf("1Password: %s", err.Error())
	}
	return HelperResult{
		Value:  val,
		Secret: true,
	}, nil
}

func normalizeOPRef(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("1Password reference cannot be empty (expected Vault/Item/field)")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", errors.New("invalid 1Password reference")
	}
	if strings.HasPrefix(trimmed, "op://") {
		trimmed = strings.TrimPrefix(trimmed, "op://")
	}
	trimmed = strings.TrimPrefix(trimmed, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" || strings.TrimSpace(parts[len(parts)-1]) == "" {
		return "", fmt.Errorf("invalid 1Password reference %q (expected Vault/Item/field)", raw)
	}
	return "op://" + trimmed, nil
}

func stringConfig(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	if v, ok := cfg[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
