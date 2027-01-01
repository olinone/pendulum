package broker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/olinone/pendulum/internal/bundle"
	"github.com/olinone/pendulum/internal/openapi"
	"github.com/olinone/pendulum/internal/plugins"
	"github.com/olinone/pendulum/internal/registry"
	"github.com/olinone/pendulum/internal/runner"
	"github.com/olinone/pendulum/internal/settings"
	"github.com/olinone/pendulum/internal/vault"
)

// Server handles local NDJSON IPC requests from the companion CLI.
type Server struct {
	addr            string
	keyStore        *vault.KeyStore
	activeWorkspace func() string
	pluginManager   *plugins.Manager
	ln              net.Listener
}

// NewServer creates a broker IPC server backed by an in-memory KeyStore.
func NewServer(addr string, ks *vault.KeyStore) *Server {
	return &Server{
		addr:     addr,
		keyStore: ks,
	}
}

// SetActiveWorkspaceProvider registers a callback returning the workspace path
// currently open in the desktop UI, used as a fallback when no --workspace flag,
// PENDULUM_WORKSPACE env var, or .pendulum marker is found.
func (s *Server) SetActiveWorkspaceProvider(fn func() string) {
	s.activeWorkspace = fn
}

// SetPluginManager registers the shared plugin manager used when executing CLI requests.
func (s *Server) SetPluginManager(m *plugins.Manager) {
	s.pluginManager = m
}

func (s *Server) resolveWorkspace(explicitFlag, cwd string) (string, error) {
	if explicitFlag != "" {
		return registry.Discover(explicitFlag, cwd)
	}
	if localDir, ok := registry.DiscoverLocal(cwd); ok {
		return localDir, nil
	}
	if s.activeWorkspace != nil {
		if active := strings.TrimSpace(s.activeWorkspace()); active != "" {
			return active, nil
		}
	}
	return registry.Discover("", cwd)
}

// Start listens on the local IPC transport and serves connections until ctx is cancelled.
func (s *Server) Start(ctx context.Context) error {
	ln, err := Listen(s.addr)
	if err != nil {
		return err
	}
	s.ln = ln

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				return nil
			}
			continue
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	enc := json.NewEncoder(conn)

	for scanner.Scan() {
		var req Request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			_ = enc.Encode(Response{
				ProtocolVersion: ProtocolVersion,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeInvalidArgs,
					Message: fmt.Sprintf("invalid JSON request: %v", err),
				},
			})
			continue
		}
		resp := s.dispatch(req)
		_ = enc.Encode(resp)
	}
}

func (s *Server) dispatch(req Request) Response {
	if req.ProtocolVersion != ProtocolVersion {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: fmt.Sprintf("unsupported protocolVersion: %d", req.ProtocolVersion),
			},
		}
	}

	switch req.Method {
	case MethodBrokerStatus:
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              true,
			Result: StatusResult{
				Unlocked:      s.keyStore.IsUnlocked(),
				AutoLockInSec: s.keyStore.AutoLockInSec(),
			},
		}
	case MethodWorkspaceList:
		list, err := registry.List()
		if err != nil {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeNotFound,
					Message: err.Error(),
				},
			}
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              true,
			Result:          list,
		}
	case MethodRequestRun:
		return s.handleRequestRun(req)
	case MethodRequestList:
		return s.handleRequestList(req)
	case MethodBundleExport:
		return s.handleBundleExport(req)
	case MethodOpenAPIImport:
		return s.handleOpenAPIImport(req)
	default:
		if !s.keyStore.IsUnlocked() {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeVaultLocked,
					Message: "Unlock Pendulum in the desktop app to run this command.",
				},
			}
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("unknown method %q", req.Method),
			},
		}
	}
}

func (s *Server) handleRequestRun(req Request) Response {
	if !s.keyStore.IsUnlocked() {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeVaultLocked,
				Message: "Unlock Pendulum in the desktop app to run this command.",
			},
		}
	}

	var params RequestRunParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}
	if params.Request == "" {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: "request identifier is required",
			},
		}
	}

	wsDir, err := s.resolveWorkspace(params.Workspace, params.Cwd)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("workspace not found: %v", err),
			},
		}
	}

	snap, err := vault.LoadWorkspace(wsDir, s.keyStore)
	if err != nil {
		code := CodeNotFound
		if errors.Is(err, vault.ErrVaultLocked) {
			code = CodeVaultLocked
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: err.Error(),
			},
		}
	}

	var target *vault.Request
	for i := range snap.Requests {
		if snap.Requests[i].ID == params.Request || strings.EqualFold(snap.Requests[i].Name, params.Request) {
			target = &snap.Requests[i]
			break
		}
	}
	if target == nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("request %q not found in workspace", params.Request),
			},
		}
	}

	if params.Preset != "" && params.Preset != "none" {
		foundPreset := false
		for _, p := range snap.Presets {
			if p.ID == params.Preset || p.Name == params.Preset {
				foundPreset = true
				break
			}
		}
		if !foundPreset {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeNotFound,
					Message: fmt.Sprintf("preset %q not found in workspace", params.Preset),
				},
			}
		}
	}

	cfg, _ := settings.Load()
	resp, err := runner.ExecuteWorkspaceRequest(context.Background(), snap, *target, runner.ExecOptions{
		ActiveEnv:           params.Env,
		Preset:              params.Preset,
		CLIOverrides:        params.Overrides,
		TimeoutMs:           params.TimeoutMs,
		ResponseOnly:        params.ResponseOnly,
		Source:              "cli",
		RedactOutput:        true,
		RecordHistory:       true,
		HistoryRetentionCap: cfg.HistoryRetentionCap,
		KeyStore:            s.keyStore,
		Proxy:               cfg.Proxy,
		PluginManager:       s.pluginManager,
	})
	if err != nil {
		code := CodeHTTPError
		msg := err.Error()
		var execErr *runner.ExecError
		if errors.As(err, &execErr) {
			code = execErr.Code
			msg = execErr.Message
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: msg,
			},
		}
	}

	return Response{
		ProtocolVersion: ProtocolVersion,
		ID:              req.ID,
		OK:              true,
		Result:          resp,
	}
}

func (s *Server) handleRequestList(req Request) Response {
	if !s.keyStore.IsUnlocked() {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeVaultLocked,
				Message: "Unlock Pendulum in the desktop app to run this command.",
			},
		}
	}

	var params RequestListParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeInvalidArgs,
					Message: fmt.Sprintf("invalid params: %v", err),
				},
			}
		}
	}

	wsDir, err := s.resolveWorkspace(params.Workspace, params.Cwd)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("workspace not found: %v", err),
			},
		}
	}

	snap, err := vault.LoadWorkspace(wsDir, s.keyStore)
	if err != nil {
		code := CodeNotFound
		if errors.Is(err, vault.ErrVaultLocked) {
			code = CodeVaultLocked
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: err.Error(),
			},
		}
	}

	colNames := make(map[string]string, len(snap.Collections))
	for _, c := range snap.Collections {
		colNames[c.ID] = c.Name
	}

	requests := make([]RequestSummary, 0, len(snap.Requests))
	for _, r := range snap.Requests {
		requests = append(requests, RequestSummary{
			ID:           r.ID,
			Name:         r.Name,
			Method:       r.Method,
			URL:          r.URL,
			CollectionID: r.CollectionID,
			Collection:   colNames[r.CollectionID],
		})
	}

	envs := make([]NamedSummary, 0, len(snap.Environments))
	for _, e := range snap.Environments {
		envs = append(envs, NamedSummary{ID: e.ID, Name: e.Name})
	}

	presets := make([]NamedSummary, 0, len(snap.Presets))
	for _, p := range snap.Presets {
		presets = append(presets, NamedSummary{ID: p.ID, Name: p.Name})
	}

	return Response{
		ProtocolVersion: ProtocolVersion,
		ID:              req.ID,
		OK:              true,
		Result: RequestListResult{
			WorkspaceID:   snap.Manifest.WorkspaceID,
			WorkspaceName: snap.Manifest.Name,
			WorkspacePath: wsDir,
			Requests:      requests,
			Environments:  envs,
			Presets:       presets,
		},
	}
}

func (s *Server) handleBundleExport(req Request) Response {
	if !s.keyStore.IsUnlocked() {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeVaultLocked,
				Message: "Unlock Pendulum in the desktop app to run this command.",
			},
		}
	}

	var params BundleExportParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeInvalidArgs,
					Message: fmt.Sprintf("invalid params: %v", err),
				},
			}
		}
	}

	mode := bundle.Mode(strings.ToLower(strings.TrimSpace(params.Mode)))
	if mode == "" {
		mode = bundle.ModePlaceholders
	}
	if mode == bundle.ModeRaw && !params.IncludeSecrets {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: "raw export requires explicit --include-secrets flag",
			},
		}
	}

	wsDir, err := s.resolveWorkspace(params.Workspace, params.Cwd)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("workspace not found: %v", err),
			},
		}
	}

	snap, err := vault.LoadWorkspace(wsDir, s.keyStore)
	if err != nil {
		code := CodeNotFound
		if errors.Is(err, vault.ErrVaultLocked) {
			code = CodeVaultLocked
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: err.Error(),
			},
		}
	}

	colID := strings.TrimSpace(params.Target)
	if strings.EqualFold(colID, "workspace") {
		colID = ""
	}

	res, err := bundle.Export(snap, bundle.ExportOptions{
		CollectionID: colID,
		Mode:         mode,
		Passphrase:   params.Passphrase,
	})
	if err != nil {
		code := CodeInvalidArgs
		if errors.Is(err, bundle.ErrCollectionNotFound) {
			code = CodeNotFound
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: err.Error(),
			},
		}
	}

	return Response{
		ProtocolVersion: ProtocolVersion,
		ID:              req.ID,
		OK:              true,
		Result:          res,
	}
}

func (s *Server) handleOpenAPIImport(req Request) Response {
	if !s.keyStore.IsUnlocked() {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeVaultLocked,
				Message: "Unlock Pendulum in the desktop app to run this command.",
			},
		}
	}

	var params OpenAPIImportParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: fmt.Sprintf("invalid params: %v", err),
			},
		}
	}
	if strings.TrimSpace(params.Source) == "" {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: "source path or URL is required",
			},
		}
	}

	wsDir, err := s.resolveWorkspace(params.Workspace, params.Cwd)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: fmt.Sprintf("workspace not found: %v", err),
			},
		}
	}

	snap, err := vault.LoadWorkspace(wsDir, s.keyStore)
	if err != nil {
		code := CodeNotFound
		if errors.Is(err, vault.ErrVaultLocked) {
			code = CodeVaultLocked
		}
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    code,
				Message: err.Error(),
			},
		}
	}

	fetchOpts := openapi.FetchOptions{
		Headers: params.Headers,
	}
	if params.TimeoutMs > 0 {
		fetchOpts.Timeout = time.Duration(params.TimeoutMs) * time.Millisecond
	}
	if params.Sync || params.CollectionID != "" {
		for _, col := range snap.Collections {
			if col.Source == nil {
				continue
			}
			if (params.CollectionID != "" && (col.ID == params.CollectionID || strings.EqualFold(col.Name, params.CollectionID))) ||
				(params.CollectionID == "" && col.Source.Location == strings.TrimSpace(params.Source)) {
				fetchOpts.ETag = col.Source.ETag
				fetchOpts.LastModified = col.Source.LastModified
				break
			}
		}
	}

	if cfg, err := settings.Load(); err == nil {
		if proxyFunc, _, err := runner.BuildProxyFunc(cfg.Proxy); err == nil {
			fetchOpts.DisableProxy = cfg.Proxy.Mode == "none"
			fetchOpts.ProxyFunc = proxyFunc
		}
	}

	loaded, err := openapi.LoadSource(context.Background(), params.Source, fetchOpts)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeHTTPError,
				Message: err.Error(),
			},
		}
	}
	if loaded.NotModified {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              true,
			Result: OpenAPIImportResult{
				NotModified: true,
				Applied:     false,
				Diff: openapi.ShapeDiff{
					Added:           []openapi.DiffItem{},
					Updated:         []openapi.DiffItem{},
					LossyOrOrphaned: []openapi.DiffItem{},
				},
			},
		}
	}

	parsed, err := openapi.ParseSpec(loaded.Raw)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeInvalidArgs,
				Message: err.Error(),
			},
		}
	}

	plan, err := openapi.PlanSync(snap, loaded, parsed, params.CollectionID, params.Sync)
	if err != nil {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Error: &ErrorPayload{
				Code:    CodeNotFound,
				Message: err.Error(),
			},
		}
	}

	out := OpenAPIImportResult{
		CollectionID:   plan.CollectionID,
		CollectionName: plan.CollectionName,
		SpecVersion:    plan.SpecVersion,
		Applied:        false,
		Diff:           plan.Diff,
	}

	if params.FailOnBreaking && plan.Diff.HasBreaking() {
		return Response{
			ProtocolVersion: ProtocolVersion,
			ID:              req.ID,
			OK:              false,
			Result:          out,
			Error: &ErrorPayload{
				Code:    CodeSyncBreaking,
				Message: fmt.Sprintf("openapi sync has %d breaking/orphaned change(s)", len(plan.Diff.LossyOrOrphaned)),
			},
		}
	}

	if !params.DryRun {
		if err := openapi.ApplyImportResult(wsDir, plan, s.keyStore); err != nil {
			return Response{
				ProtocolVersion: ProtocolVersion,
				ID:              req.ID,
				OK:              false,
				Error: &ErrorPayload{
					Code:    CodeHTTPError,
					Message: err.Error(),
				},
			}
		}
		out.Applied = true
	}

	return Response{
		ProtocolVersion: ProtocolVersion,
		ID:              req.ID,
		OK:              true,
		Result:          out,
	}
}

// Call sends a single NDJSON request to the local broker and returns its response.
func Call(addr string, req Request) (*Response, error) {
	if req.ProtocolVersion == 0 {
		req.ProtocolVersion = ProtocolVersion
	}
	conn, err := Dial(addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, err
	}
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
