package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/olinone/pendulum/internal/broker"
)

// Version is injected at build time via -ldflags "-X main.Version=vX.Y.Z".
var Version = "dev"

// brokerAddr overrides the default local IPC address (used by tests).
var brokerAddr string

type overrideMap map[string]string

func (m overrideMap) String() string { return "" }

func (m overrideMap) Set(val string) error {
	k, v, ok := strings.Cut(val, "=")
	if !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("override must be in key=value format: %q", val)
	}
	m[strings.TrimSpace(k)] = v
	return nil
}

type headerMap map[string]string

func (m headerMap) String() string { return "" }

func (m headerMap) Set(val string) error {
	k, v, ok := strings.Cut(val, ":")
	if !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("header must be in 'Key: Value' format: %q", val)
	}
	m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	return nil
}

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	if len(args) < 1 {
		printUsage()
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	subcmd := args[0]
	switch subcmd {
	case "status":
		return runStatus(args[1:])
	case "workspaces":
		return runWorkspaces(args[1:])
	case "list", "requests":
		return runList(args[1:])
	case "run":
		return runRequest(args[1:])
	case "import":
		return runImport(args[1:])
	case "export":
		return runExport(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("pendulum %s\n", Version)
		return 0
	case "-h", "--help", "help":
		printUsage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", subcmd)
		printUsage()
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Pendulum CLI - Local, secure, Git-friendly REST client

Usage:
  pendulum version
  pendulum status
  pendulum workspaces [--json]
  pendulum list [--workspace <path|name|id>] [--envs] [--presets] [--json]
  pendulum requests [--workspace <path|name|id>] [--envs] [--presets] [--json]
  pendulum run <request> [-preset <preset>] [-env <env>] [-override k=v] [--workspace <path|name|id>] [--timeout <ms>] [--response-only] [--json]
  pendulum import <path-or-url> [--sync] [--collection <id|name>] [--dry-run] [--fail-on-breaking] [-H "Key: Value"] [--timeout <ms>] [--workspace <path|name|id>] [--json]
  pendulum export [workspace|<collection>] --mode <placeholders|raw|encrypted> [--include-secrets] [--passphrase <pw>] [--output <file>] [--workspace <path|name|id>] [--json]`)
}

func runStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-status",
		Method: broker.MethodBrokerStatus,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	return printResponse(resp, *asJSON)
}

func runWorkspaces(args []string) int {
	fs := flag.NewFlagSet("workspaces", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-workspaces",
		Method: broker.MethodWorkspaceList,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	return printResponse(resp, *asJSON)
}

func runList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "workspace path, name, or ID")
	showEnvs := fs.Bool("envs", false, "also list environments")
	showPresets := fs.Bool("presets", false, "also list presets")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"workspace": true})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	cwd, _ := os.Getwd()
	params, _ := json.Marshal(broker.RequestListParams{
		Workspace: *workspace,
		Cwd:       cwd,
	})

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-list",
		Method: broker.MethodRequestList,
		Params: params,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	if !resp.OK || *asJSON {
		return printResponse(resp, *asJSON)
	}

	raw, err := json.Marshal(resp.Result)
	if err != nil {
		return printResponse(resp, false)
	}
	var res broker.RequestListResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return printResponse(resp, false)
	}

	fmt.Printf("Workspace: %s (%s)\n\n", res.WorkspaceName, res.WorkspacePath)
	if len(res.Requests) == 0 {
		fmt.Println("No requests in workspace.")
	} else {
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tMETHOD\tNAME\tCOLLECTION\tURL")
		for _, r := range res.Requests {
			col := r.Collection
			if col == "" {
				col = "-"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Method, r.Name, col, r.URL)
		}
		_ = w.Flush()
	}

	if *showEnvs {
		fmt.Println("\nEnvironments:")
		if len(res.Environments) == 0 {
			fmt.Println("  (none)")
		} else {
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME")
			for _, e := range res.Environments {
				fmt.Fprintf(w, "%s\t%s\n", e.ID, e.Name)
			}
			_ = w.Flush()
		}
	}

	if *showPresets {
		fmt.Println("\nPresets:")
		if len(res.Presets) == 0 {
			fmt.Println("  (none)")
		} else {
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME")
			for _, p := range res.Presets {
				fmt.Fprintf(w, "%s\t%s\n", p.ID, p.Name)
			}
			_ = w.Flush()
		}
	}

	return 0
}

func runRequest(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "workspace path, name, or ID")
	preset := fs.String("preset", "", "preset name or ID")
	env := fs.String("env", "", "environment name")
	timeoutMs := fs.Int("timeout", 0, "request timeout in milliseconds")
	responseOnly := fs.Bool("response-only", false, "omit resolved URL, headers, and variable bindings")
	asJSON := fs.Bool("json", false, "output JSON")
	overrides := make(overrideMap)
	fs.Var(overrides, "override", "variable override in key=value form (repeatable)")
	if err := fs.Parse(reorderArgs(args, map[string]bool{
		"workspace": true,
		"preset":    true,
		"env":       true,
		"timeout":   true,
		"override":  true,
	})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: pendulum run <request> [flags]")
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	cwd, _ := os.Getwd()
	params, _ := json.Marshal(broker.RequestRunParams{
		Workspace:    *workspace,
		Cwd:          cwd,
		Request:      fs.Arg(0),
		Preset:       *preset,
		Env:          *env,
		Overrides:    overrides,
		TimeoutMs:    *timeoutMs,
		ResponseOnly: *responseOnly,
	})

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-run",
		Method: broker.MethodRequestRun,
		Params: params,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	return printResponse(resp, *asJSON)
}

func runImport(args []string) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "workspace path, name, or ID")
	collection := fs.String("collection", "", "target collection ID or name")
	sync := fs.Bool("sync", false, "sync into an existing collection linked to the same source")
	dryRun := fs.Bool("dry-run", false, "preview shape diff without modifying workspace files")
	failOnBreaking := fs.Bool("fail-on-breaking", false, "exit with code 4 if breaking or orphaned changes are detected")
	timeoutMs := fs.Int("timeout", 0, "fetch timeout in milliseconds for remote spec URLs")
	asJSON := fs.Bool("json", false, "output raw broker JSON envelope")
	headers := make(headerMap)
	fs.Var(headers, "H", "request header in 'Key: Value' form (repeatable)")
	if err := fs.Parse(reorderArgs(args, map[string]bool{
		"workspace":  true,
		"collection": true,
		"timeout":    true,
		"H":          true,
	})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: pendulum import <path-or-url> [flags]")
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	cwd, _ := os.Getwd()
	params, _ := json.Marshal(broker.OpenAPIImportParams{
		Workspace:      *workspace,
		Cwd:            cwd,
		Source:         fs.Arg(0),
		CollectionID:   *collection,
		Sync:           *sync,
		DryRun:         *dryRun,
		FailOnBreaking: *failOnBreaking,
		Headers:        headers,
		TimeoutMs:      *timeoutMs,
	})

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-import",
		Method: broker.MethodOpenAPIImport,
		Params: params,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(resp)
		if !resp.OK && resp.Error != nil {
			return broker.ExitCodeForError(resp.Error.Code)
		}
		return 0
	}

	if resp.Result != nil {
		raw, err := json.Marshal(resp.Result)
		if err == nil {
			var res broker.OpenAPIImportResult
			if json.Unmarshal(raw, &res) == nil {
				if res.NotModified {
					fmt.Println("OpenAPI spec not modified (304).")
					return 0
				}
				status := "Preview"
				if res.Applied {
					status = "Applied"
				}
				fmt.Printf("%s OpenAPI %s → %s (%s)\n", status, res.SpecVersion, res.CollectionName, res.CollectionID)
				fmt.Printf("  Added: %d | Updated: %d | Will Be Lost / Orphaned: %d\n",
					len(res.Diff.Added), len(res.Diff.Updated), len(res.Diff.LossyOrOrphaned))
				for _, item := range res.Diff.Added {
					fmt.Printf("  + %s %s (%s)\n", item.Method, item.Path, item.Reason)
				}
				for _, item := range res.Diff.Updated {
					fmt.Printf("  ~ %s %s (%s)\n", item.Method, item.Path, item.Reason)
				}
				for _, item := range res.Diff.LossyOrOrphaned {
					fmt.Printf("  ! %s %s (%s)\n", item.Method, item.Path, item.Reason)
				}
			}
		}
	}

	if !resp.OK && resp.Error != nil {
		fmt.Fprintf(os.Stderr, "error [%s]: %s\n", resp.Error.Code, resp.Error.Message)
		return broker.ExitCodeForError(resp.Error.Code)
	}
	return 0
}

func runExport(args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "workspace path, name, or ID")
	mode := fs.String("mode", "placeholders", "export mode: placeholders, raw, or encrypted")
	includeSecrets := fs.Bool("include-secrets", false, "required opt-in when using --mode raw")
	passphrase := fs.String("passphrase", "", "custom passphrase for encrypted export (auto-generated if omitted)")
	output := fs.String("output", "", "file path to write exported bundle (defaults to stdout)")
	asJSON := fs.Bool("json", false, "output raw broker JSON envelope")
	if err := fs.Parse(reorderArgs(args, map[string]bool{
		"workspace":  true,
		"mode":       true,
		"passphrase": true,
		"output":     true,
	})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return broker.ExitCodeForError(broker.CodeInvalidArgs)
	}

	target := "workspace"
	if fs.NArg() >= 1 {
		target = fs.Arg(0)
	}

	cwd, _ := os.Getwd()
	params, _ := json.Marshal(broker.BundleExportParams{
		Workspace:      *workspace,
		Cwd:            cwd,
		Target:         target,
		Mode:           *mode,
		IncludeSecrets: *includeSecrets,
		Passphrase:     *passphrase,
	})

	resp, err := broker.Call(brokerAddr, broker.Request{
		ID:     "cli-export",
		Method: broker.MethodBundleExport,
		Params: params,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Pendulum desktop app is not running or locked.")
		return broker.ExitCodeForError(broker.CodeVaultLocked)
	}
	if !resp.OK || *asJSON {
		return printResponse(resp, *asJSON)
	}

	raw, err := json.Marshal(resp.Result)
	if err != nil {
		return printResponse(resp, false)
	}
	var res struct {
		Filename            string `json:"filename"`
		Mode                string `json:"mode"`
		Content             string `json:"content"`
		Passphrase          string `json:"passphrase"`
		GeneratedPassphrase bool   `json:"generatedPassphrase"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return printResponse(resp, false)
	}

	if *output != "" {
		if err := os.WriteFile(*output, []byte(res.Content), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "failed to write %s: %v\n", *output, err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "Exported %s (%s) to %s\n", target, res.Mode, *output)
	} else {
		fmt.Println(res.Content)
	}

	if res.GeneratedPassphrase && res.Passphrase != "" {
		fmt.Fprintf(os.Stderr, "\nOne-time decryption passphrase (shown once): %s\n", res.Passphrase)
	}
	return 0
}

func reorderArgs(args []string, valueFlags map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			positional = append(positional, a)
		}
	}
	return append(flags, positional...)
}

func printResponse(resp *broker.Response, asJSON bool) int {
	if !resp.OK && resp.Error != nil {
		if asJSON {
			_ = json.NewEncoder(os.Stdout).Encode(resp)
		} else {
			fmt.Fprintf(os.Stderr, "error [%s]: %s\n", resp.Error.Code, resp.Error.Message)
		}
		return broker.ExitCodeForError(resp.Error.Code)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(resp.Result)
	return 0
}
