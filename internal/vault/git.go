package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type GitCommitResult struct {
	Message string `json:"message"`
	Branch  string `json:"branch,omitempty"`
	PRURL   string `json:"prUrl,omitempty"`
}

type GitFileChange struct {
	Status string `json:"status"`
	Path   string `json:"path"`
}

type GitStatus struct {
	IsRepo           bool            `json:"isRepo"`
	RepoRoot         string          `json:"repoRoot,omitempty"`
	Branch           string          `json:"branch,omitempty"`
	Branches         []string        `json:"branches,omitempty"`
	LocalBranches    []string        `json:"localBranches,omitempty"`
	PrunableBranches []string        `json:"prunableBranches,omitempty"`
	HasRemote        bool            `json:"hasRemote"`
	Ahead            int             `json:"ahead"`
	Behind           int             `json:"behind"`
	Changes          []GitFileChange `json:"changes"`
}

type GitPruneResult struct {
	Deleted []string  `json:"deleted"`
	Status  GitStatus `json:"status"`
}

var skipWalkDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	".angular":     true,
	".next":        true,
	"target":       true,
	"__pycache__":  true,
	".venv":        true,
}

const maxWorkspaceWalkDepth = 5

// DetectWorkspaceGit walks up from dir looking for a .git directory or file
// (worktree/submodule pointer) and reads HEAD without spawning a git subprocess.
func DetectWorkspaceGit(dir string) (bool, string) {
	if strings.TrimSpace(dir) == "" {
		return false, ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false, ""
	}
	cur := abs
	for {
		dotGit := filepath.Join(cur, ".git")
		info, statErr := os.Stat(dotGit)
		if statErr == nil {
			gitDir := ""
			if info.IsDir() {
				gitDir = dotGit
			} else if raw, readErr := os.ReadFile(dotGit); readErr == nil {
				line := strings.TrimSpace(string(raw))
				if strings.HasPrefix(line, "gitdir:") {
					target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
					if target != "" {
						if !filepath.IsAbs(target) {
							target = filepath.Join(cur, target)
						}
						gitDir = target
					}
				}
			}
			if gitDir == "" {
				return true, ""
			}
			headRaw, headErr := os.ReadFile(filepath.Join(gitDir, "HEAD"))
			if headErr != nil {
				return true, ""
			}
			head := strings.TrimSpace(string(headRaw))
			if strings.HasPrefix(head, "ref: refs/heads/") {
				return true, strings.TrimPrefix(head, "ref: refs/heads/")
			}
			if len(head) >= 7 {
				isHex := true
				for i := 0; i < 7; i++ {
					c := head[i]
					if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
						isHex = false
						break
					}
				}
				if isHex {
					return true, head[:7]
				}
			}
			return true, ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false, ""
		}
		cur = parent
	}
}

// ValidateGitURL trims rawURL and rejects empty strings, leading dashes (to
// prevent Git option injection), and embedded whitespace/newlines.
func ValidateGitURL(rawURL string) (string, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return "", errors.New("repository URL cannot be empty")
	}
	if strings.HasPrefix(u, "-") {
		return "", errors.New("repository URL must not start with '-'")
	}
	if strings.ContainsAny(u, " \t\r\n") {
		return "", errors.New("repository URL must not contain whitespace")
	}
	return u, nil
}

// RepoNameFromURL derives a sanitized directory name from a Git URL or path.
func RepoNameFromURL(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	u = strings.TrimRight(u, `/\`)
	u = strings.TrimSuffix(u, ".git")
	u = strings.TrimRight(u, `/\`)

	last := u
	if idx := strings.LastIndexAny(last, `/\:`); idx >= 0 {
		last = last[idx+1:]
	}
	if strings.TrimSpace(last) == "" {
		return "workspace"
	}
	return sanitizeID(last)
}

func isValidWorkspaceDir(dir string) bool {
	var m Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &m); err != nil {
		return false
	}
	return m.SchemaVersion > 0 && m.WorkspaceID != ""
}

// FindWorkspacesInDir returns all Pendulum workspace directories under root.
// If root itself contains a valid manifest.json, only root is returned.
func FindWorkspacesInDir(root string) ([]string, error) {
	if isValidWorkspaceDir(root) {
		return []string{root}, nil
	}

	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if path != root {
			if skipWalkDirs[d.Name()] {
				return filepath.SkipDir
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil {
				depth := strings.Count(filepath.ToSlash(rel), "/") + 1
				if depth > maxWorkspaceWalkDepth {
					return filepath.SkipDir
				}
			}
			if isValidWorkspaceDir(path) {
				found = append(found, path)
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(found)
	return found, nil
}

func isDirEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// CloneWorkspaceRepo clones repoURL into destDir (or destDir/<repoName> when
// destDir already exists and is non-empty) and discovers Pendulum workspaces
// inside the cloned repository.
func CloneWorkspaceRepo(ctx context.Context, repoURL, destDir string) (string, []string, error) {
	cleanURL, err := ValidateGitURL(repoURL)
	if err != nil {
		return "", nil, err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil, errors.New("git is not installed or not found on PATH")
	}
	resolved, err := ExpandWorkspacePath(destDir)
	if err != nil {
		return "", nil, err
	}

	targetDir := resolved
	if info, statErr := os.Stat(resolved); statErr == nil {
		if !info.IsDir() {
			return "", nil, errors.New("destination path is not a directory")
		}
		empty, readErr := isDirEmpty(resolved)
		if readErr != nil {
			return "", nil, readErr
		}
		if !empty {
			candidate := filepath.Join(resolved, RepoNameFromURL(cleanURL))
			if cInfo, cErr := os.Stat(candidate); cErr == nil {
				if !cInfo.IsDir() {
					return "", nil, errors.New("destination folder already exists and is not empty")
				}
				cEmpty, cReadErr := isDirEmpty(candidate)
				if cReadErr != nil {
					return "", nil, cReadErr
				}
				if !cEmpty {
					return "", nil, errors.New("destination folder already exists and is not empty")
				}
			}
			targetDir = candidate
		}
	}

	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return "", nil, err
	}

	cmd := exec.CommandContext(ctx, "git", "clone", "--", cleanURL, targetDir)
	configureCommand(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", nil, fmt.Errorf("git clone failed: %s", msg)
	}

	workspaces, err := FindWorkspacesInDir(targetDir)
	if err != nil {
		return targetDir, nil, err
	}
	return targetDir, workspaces, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	configureCommand(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return msg, fmt.Errorf("git %s failed: %s", args[0], msg)
	}
	return string(out), nil
}

func firstRemote(ctx context.Context, dir string) (string, bool) {
	out, err := runGit(ctx, dir, "remote")
	if err != nil {
		return "", false
	}
	var first string
	for _, line := range strings.Split(out, "\n") {
		r := strings.TrimSpace(line)
		if r == "" {
			continue
		}
		if r == "origin" {
			return "origin", true
		}
		if first == "" {
			first = r
		}
	}
	if first == "" {
		return "", false
	}
	return first, true
}

func hasUpstream(ctx context.Context, dir string) bool {
	out, err := runGit(ctx, dir, "rev-parse", "--abbrev-ref", "@{u}")
	return err == nil && strings.TrimSpace(out) != ""
}

func hasHeadCommit(ctx context.Context, dir string) bool {
	_, err := runGit(ctx, dir, "rev-parse", "--verify", "HEAD")
	return err == nil
}

func unquoteGitPath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if u, err := strconv.Unquote(p); err == nil {
			return u
		}
	}
	return p
}

// GetGitStatus returns Git repository state scoped to workspaceDir.
// Non-Git directories return IsRepo=false without an error.
func GetGitStatus(ctx context.Context, workspaceDir string) (GitStatus, error) {
	empty := GitStatus{IsRepo: false, Changes: []GitFileChange{}}
	if _, err := exec.LookPath("git"); err != nil {
		return empty, nil
	}
	rawRoot, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return empty, nil
	}
	repoRoot := strings.TrimSpace(rawRoot)

	// Normalize symlinks (e.g. macOS /var -> /private/var) so relative prefixes match.
	evalRoot := repoRoot
	if r, err := filepath.EvalSymlinks(repoRoot); err == nil {
		evalRoot = r
	}
	evalWS := workspaceDir
	if w, err := filepath.EvalSymlinks(workspaceDir); err == nil {
		evalWS = w
	}
	relWS, relErr := filepath.Rel(evalRoot, evalWS)
	relPrefix := ""
	if relErr == nil && relWS != "." && relWS != "" && !strings.HasPrefix(relWS, "..") {
		relPrefix = filepath.ToSlash(relWS) + "/"
	}

	status := GitStatus{
		IsRepo:   true,
		RepoRoot: repoRoot,
		Changes:  []GitFileChange{},
	}

	if b, err := runGit(ctx, workspaceDir, "symbolic-ref", "--short", "HEAD"); err == nil {
		status.Branch = strings.TrimSpace(b)
	} else if b, err := runGit(ctx, workspaceDir, "rev-parse", "--short", "HEAD"); err == nil {
		status.Branch = strings.TrimSpace(b)
	}

	remote, hasRemote := firstRemote(ctx, workspaceDir)
	status.HasRemote = hasRemote

	branchSet := make(map[string]bool)
	localSet := make(map[string]bool)
	if status.Branch != "" {
		branchSet[status.Branch] = true
	}
	if localOut, err := runGit(ctx, workspaceDir, "for-each-ref", "--format=%(refname:short)", "refs/heads"); err == nil {
		for _, line := range strings.Split(localOut, "\n") {
			b := strings.TrimSpace(line)
			if b != "" {
				branchSet[b] = true
				localSet[b] = true
			}
		}
	}
	localBranches := make([]string, 0, len(localSet))
	for b := range localSet {
		localBranches = append(localBranches, b)
	}
	sort.Strings(localBranches)
	status.LocalBranches = localBranches

	if remoteOut, err := runGit(ctx, workspaceDir, "for-each-ref", "--format=%(refname:short)", "refs/remotes"); err == nil {
		for _, line := range strings.Split(remoteOut, "\n") {
			r := strings.TrimSpace(line)
			if r == "" || strings.HasSuffix(r, "/HEAD") {
				continue
			}
			if _, short, ok := strings.Cut(r, "/"); ok && short != "" {
				branchSet[short] = true
			}
		}
	}
	branches := make([]string, 0, len(branchSet))
	for b := range branchSet {
		branches = append(branches, b)
	}
	sort.Strings(branches)
	status.Branches = branches

	gone, merged := findPrunableBranches(ctx, workspaceDir, status.Branch, remote)
	prunableSet := make(map[string]bool, len(gone)+len(merged))
	for b := range gone {
		prunableSet[b] = true
	}
	for b := range merged {
		prunableSet[b] = true
	}
	if len(prunableSet) > 0 {
		prunable := make([]string, 0, len(prunableSet))
		for b := range prunableSet {
			prunable = append(prunable, b)
		}
		sort.Strings(prunable)
		status.PrunableBranches = prunable
	}

	if counts, err := runGit(ctx, workspaceDir, "rev-list", "--left-right", "--count", "@{u}...HEAD"); err == nil {
		fields := strings.Fields(counts)
		if len(fields) == 2 {
			status.Behind, _ = strconv.Atoi(fields[0])
			status.Ahead, _ = strconv.Atoi(fields[1])
		}
	} else if hasRemote && status.Branch != "" {
		if counts, fbErr := runGit(ctx, workspaceDir, "rev-list", "--left-right", "--count", remote+"/"+status.Branch+"...HEAD"); fbErr == nil {
			fields := strings.Fields(counts)
			if len(fields) == 2 {
				status.Behind, _ = strconv.Atoi(fields[0])
				status.Ahead, _ = strconv.Atoi(fields[1])
			}
		}
	}

	porcelain, err := runGit(ctx, workspaceDir, "status", "--porcelain=v1", "-uall", "--", ".")
	if err != nil {
		return status, err
	}
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 {
			continue
		}
		code := strings.TrimSpace(line[:2])
		rawPath := line[3:]
		if idx := strings.Index(rawPath, " -> "); idx >= 0 {
			rawPath = rawPath[idx+4:]
		}
		p := filepath.ToSlash(unquoteGitPath(rawPath))
		if relPrefix != "" && strings.HasPrefix(p, relPrefix) {
			p = strings.TrimPrefix(p, relPrefix)
		}
		status.Changes = append(status.Changes, GitFileChange{
			Status: code,
			Path:   p,
		})
	}
	return status, nil
}

// GitFetch runs a quiet read-only fetch with --prune against the remote and
// returns the refreshed GitStatus. Network/offline errors are ignored so
// background polling remains non-intrusive.
func GitFetch(ctx context.Context, workspaceDir string) (GitStatus, error) {
	st, err := GetGitStatus(ctx, workspaceDir)
	if err != nil || !st.IsRepo || !st.HasRemote {
		return st, err
	}
	_, _ = runGit(ctx, workspaceDir, "fetch", "--quiet", "--prune")
	return GetGitStatus(ctx, workspaceDir)
}

// GitPull pulls updates from the configured remote without rebasing or launching an editor.
func GitPull(ctx context.Context, workspaceDir string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return "", errors.New("workspace is not inside a Git repository")
	}
	remote, ok := firstRemote(ctx, workspaceDir)
	if !ok {
		return "", errors.New("no Git remote configured")
	}

	var out string
	var err error
	if hasUpstream(ctx, workspaceDir) {
		out, err = runGit(ctx, workspaceDir, "pull", "--no-rebase", "--no-edit", "--prune")
	} else {
		branch := ""
		if b, bErr := runGit(ctx, workspaceDir, "symbolic-ref", "--short", "HEAD"); bErr == nil {
			branch = strings.TrimSpace(b)
		}
		if branch == "" {
			return "", errors.New("no upstream branch configured")
		}
		out, err = runGit(ctx, workspaceDir, "pull", "--no-rebase", "--no-edit", "--prune", remote, branch)
		if err != nil {
			lower := strings.ToLower(out)
			if strings.Contains(lower, "couldn't find remote ref") || strings.Contains(lower, "does not appear to be a git repository") && strings.Contains(lower, "empty") {
				return "Remote repository is empty — commit and push first.", nil
			}
		}
	}
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return "Already up to date.", nil
	}
	return trimmed, nil
}

func resolveWorkspaceRelPath(workspaceDir, relPath string) (string, string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", "", errors.New("invalid workspace file path")
	}
	clean := filepath.Clean(filepath.FromSlash(trimmed))
	full := filepath.Join(workspaceDir, clean)
	rel, err := filepath.Rel(workspaceDir, full)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", errors.New("file path escapes workspace directory")
	}
	return full, filepath.ToSlash(rel), nil
}

func remoteURL(ctx context.Context, dir, remote string) string {
	out, err := runGit(ctx, dir, "remote", "get-url", remote)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func detectDefaultBranch(ctx context.Context, dir, remote string) string {
	if remote == "" {
		return ""
	}
	out, err := runGit(ctx, dir, "symbolic-ref", "--short", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		return ""
	}
	ref := strings.TrimSpace(out)
	return strings.TrimPrefix(ref, remote+"/")
}

func isDefaultBranch(branch, detected string) bool {
	if branch == "main" || branch == "master" {
		return true
	}
	return detected != "" && branch == detected
}

func parseRemoteHostAndPath(rawURL string) (host, repoPath string) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return "", ""
	}
	if strings.Contains(u, "://") {
		parsed, err := url.Parse(u)
		if err != nil {
			return "", ""
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "ssh", "git":
		default:
			return "", ""
		}
		host = strings.ToLower(parsed.Hostname())
		repoPath = strings.Trim(parsed.Path, "/")
	} else if colonIdx := strings.IndexByte(u, ':'); colonIdx > 0 && !strings.Contains(u[:colonIdx], "/") {
		hostPart := u[:colonIdx]
		if atIdx := strings.LastIndexByte(hostPart, '@'); atIdx >= 0 {
			hostPart = hostPart[atIdx+1:]
		}
		host = strings.ToLower(strings.TrimSpace(hostPart))
		repoPath = strings.Trim(strings.TrimSpace(u[colonIdx+1:]), "/")
	} else {
		return "", ""
	}
	repoPath = strings.TrimSuffix(repoPath, ".git")
	repoPath = strings.Trim(repoPath, "/")
	if host == "" || repoPath == "" || !strings.Contains(repoPath, "/") || strings.Contains(repoPath, "..") {
		return "", ""
	}
	return host, repoPath
}

func escapeBranchPath(branch string) string {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// BuildPRURL builds a new pull/merge request URL for supported Git hosts.
// Returns an empty string for unrecognized hosts or invalid URLs/branches.
func BuildPRURL(rawRemoteURL, branch string) string {
	return BuildPRURLWithTitle(rawRemoteURL, branch, "")
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// BuildPRURLWithTitle builds a new pull/merge request URL for supported Git
// hosts, pre-filling the title from the first non-empty line when provided.
func BuildPRURLWithTitle(rawRemoteURL, branch, title string) string {
	b := strings.TrimSpace(branch)
	if b == "" || b == "HEAD" {
		return ""
	}
	host, repoPath := parseRemoteHostAndPath(rawRemoteURL)
	if host == "" || repoPath == "" {
		return ""
	}
	cleanTitle := firstNonEmptyLine(title)
	switch host {
	case "github.com":
		if cleanTitle != "" {
			return fmt.Sprintf("https://github.com/%s/compare/%s?expand=1&title=%s", repoPath, escapeBranchPath(b), url.QueryEscape(cleanTitle))
		}
		return fmt.Sprintf("https://github.com/%s/pull/new/%s", repoPath, escapeBranchPath(b))
	case "gitlab.com":
		if cleanTitle != "" {
			return fmt.Sprintf("https://gitlab.com/%s/-/merge_requests/new?merge_request[source_branch]=%s&merge_request[title]=%s", repoPath, url.QueryEscape(b), url.QueryEscape(cleanTitle))
		}
		return fmt.Sprintf("https://gitlab.com/%s/-/merge_requests/new?merge_request[source_branch]=%s", repoPath, url.QueryEscape(b))
	case "bitbucket.org":
		if cleanTitle != "" {
			return fmt.Sprintf("https://bitbucket.org/%s/pull-requests/new?source=%s&title=%s", repoPath, url.QueryEscape(b), url.QueryEscape(cleanTitle))
		}
		return fmt.Sprintf("https://bitbucket.org/%s/pull-requests/new?source=%s", repoPath, url.QueryEscape(b))
	default:
		return ""
	}
}

// GitDiscardFile reverts a tracked workspace file to HEAD, or deletes an untracked file.
func GitDiscardFile(ctx context.Context, workspaceDir, relPath string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return errors.New("workspace is not inside a Git repository")
	}
	full, gitPath, err := resolveWorkspaceRelPath(workspaceDir, relPath)
	if err != nil {
		return err
	}

	if hasHeadCommit(ctx, workspaceDir) {
		if _, headErr := runGit(ctx, workspaceDir, "cat-file", "-e", "HEAD:./"+gitPath); headErr == nil {
			_, err = runGit(ctx, workspaceDir, "checkout", "HEAD", "--", gitPath)
			return err
		}
	}

	_, _ = runGit(ctx, workspaceDir, "rm", "--cached", "--ignore-unmatch", "--", gitPath)
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// GitCommitAndPushWithOptions optionally creates a new branch, commits either
// the specified workspace-relative files or all changed files in workspaceDir,
// and pushes to the configured remote.
func GitCommitAndPushWithOptions(ctx context.Context, workspaceDir, message string, files []string, newBranch string) (GitCommitResult, error) {
	status, err := GetGitStatus(ctx, workspaceDir)
	if err != nil {
		return GitCommitResult{}, err
	}
	if !status.IsRepo {
		return GitCommitResult{}, errors.New("workspace is not inside a Git repository")
	}

	msg := strings.TrimSpace(message)
	branchToCreate := strings.TrimSpace(newBranch)

	var stagePaths []string
	if len(files) > 0 {
		seen := make(map[string]bool, len(files))
		for _, f := range files {
			_, gitPath, pathErr := resolveWorkspaceRelPath(workspaceDir, f)
			if pathErr != nil {
				return GitCommitResult{}, pathErr
			}
			if !seen[gitPath] {
				seen[gitPath] = true
				stagePaths = append(stagePaths, gitPath)
			}
		}
	}

	shouldCommit := len(stagePaths) > 0 || len(status.Changes) > 0
	if shouldCommit && msg == "" {
		return GitCommitResult{}, errors.New("commit message cannot be empty")
	}

	curBranch := status.Branch
	if branchToCreate != "" {
		if err := GitCreateBranch(ctx, workspaceDir, branchToCreate); err != nil {
			return GitCommitResult{}, err
		}
		curBranch = branchToCreate
	}

	committed := false
	upstreamExists := hasUpstream(ctx, workspaceDir)
	headExists := hasHeadCommit(ctx, workspaceDir)

	if shouldCommit {
		if len(stagePaths) > 0 {
			addArgs := append([]string{"add", "-A", "--"}, stagePaths...)
			if _, err := runGit(ctx, workspaceDir, addArgs...); err != nil {
				return GitCommitResult{}, err
			}
			commitArgs := append([]string{"commit", "-m", msg, "--"}, stagePaths...)
			if _, err := runGit(ctx, workspaceDir, commitArgs...); err != nil {
				return GitCommitResult{}, err
			}
		} else {
			if _, err := runGit(ctx, workspaceDir, "add", "-A", "--", "."); err != nil {
				return GitCommitResult{}, err
			}
			if headExists {
				if _, err := runGit(ctx, workspaceDir, "commit", "-m", msg, "--", "."); err != nil {
					return GitCommitResult{}, err
				}
			} else {
				if _, err := runGit(ctx, workspaceDir, "commit", "-m", msg); err != nil {
					return GitCommitResult{}, err
				}
			}
		}
		committed = true
	} else if !status.HasRemote {
		return GitCommitResult{Message: "Nothing to commit.", Branch: curBranch}, nil
	} else if !headExists {
		return GitCommitResult{Message: "Nothing to commit or push.", Branch: curBranch}, nil
	} else if upstreamExists && status.Ahead == 0 && branchToCreate == "" {
		return GitCommitResult{Message: "Nothing to commit or push.", Branch: curBranch}, nil
	}

	if !status.HasRemote {
		return GitCommitResult{Message: "Committed locally (no Git remote configured).", Branch: curBranch}, nil
	}

	remote, ok := firstRemote(ctx, workspaceDir)
	if !ok {
		return GitCommitResult{Message: "Committed locally (no Git remote configured).", Branch: curBranch}, nil
	}

	if upstreamExists {
		if _, err := runGit(ctx, workspaceDir, "push"); err != nil {
			return GitCommitResult{}, err
		}
	} else {
		if _, err := runGit(ctx, workspaceDir, "push", "-u", remote, "HEAD"); err != nil {
			return GitCommitResult{}, err
		}
	}

	res := GitCommitResult{
		Message: "Pushed to remote.",
		Branch:  curBranch,
	}
	if committed {
		res.Message = "Committed and pushed."
	}
	defaultBranch := detectDefaultBranch(ctx, workspaceDir, remote)
	if curBranch != "" && !isDefaultBranch(curBranch, defaultBranch) {
		res.PRURL = BuildPRURLWithTitle(remoteURL(ctx, workspaceDir, remote), curBranch, msg)
	}
	return res, nil
}

// GitCommitAndPush stages and commits only files inside workspaceDir, then pushes
// to the configured remote (setting upstream on the first push if needed).
func GitCommitAndPush(ctx context.Context, workspaceDir, message string) (string, error) {
	res, err := GitCommitAndPushWithOptions(ctx, workspaceDir, message, nil, "")
	return res.Message, err
}

// ValidateBranchName trims raw and verifies it is a valid Git branch name.
func ValidateBranchName(ctx context.Context, dir, raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("branch name cannot be empty")
	}
	if strings.HasPrefix(name, "-") {
		return "", errors.New("branch name must not start with '-'")
	}
	if _, err := runGit(ctx, dir, "check-ref-format", "--branch", name); err != nil {
		return "", fmt.Errorf("invalid branch name %q", name)
	}
	return name, nil
}

func listRemotes(ctx context.Context, dir string) []string {
	out, err := runGit(ctx, dir, "remote")
	if err != nil {
		return nil
	}
	var origin []string
	var others []string
	for _, line := range strings.Split(out, "\n") {
		r := strings.TrimSpace(line)
		if r == "" {
			continue
		}
		if r == "origin" {
			origin = append(origin, r)
		} else {
			others = append(others, r)
		}
	}
	return append(origin, others...)
}

// GitSwitchBranch switches to an existing local branch, or creates a tracking
// local branch for a matching remote branch (preferring origin).
func GitSwitchBranch(ctx context.Context, workspaceDir, branch string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return errors.New("workspace is not inside a Git repository")
	}
	name, err := ValidateBranchName(ctx, workspaceDir, branch)
	if err != nil {
		return err
	}
	if cur, curErr := runGit(ctx, workspaceDir, "symbolic-ref", "--short", "HEAD"); curErr == nil && strings.TrimSpace(cur) == name {
		return nil
	}
	if _, err := runGit(ctx, workspaceDir, "show-ref", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		_, err = runGit(ctx, workspaceDir, "checkout", name)
		return err
	}
	for _, r := range listRemotes(ctx, workspaceDir) {
		ref := "refs/remotes/" + r + "/" + name
		if _, err := runGit(ctx, workspaceDir, "show-ref", "--verify", "--quiet", ref); err == nil {
			_, err = runGit(ctx, workspaceDir, "checkout", "-t", r+"/"+name)
			return err
		}
	}
	return fmt.Errorf("branch %q not found", name)
}

// GitCreateBranch creates and switches to a new branch from the current HEAD.
func GitCreateBranch(ctx context.Context, workspaceDir, branch string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return errors.New("workspace is not inside a Git repository")
	}
	name, err := ValidateBranchName(ctx, workspaceDir, branch)
	if err != nil {
		return err
	}
	if _, err := runGit(ctx, workspaceDir, "show-ref", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		return fmt.Errorf("branch %q already exists", name)
	}
	_, err = runGit(ctx, workspaceDir, "checkout", "-b", name)
	return err
}

func findPrunableBranches(ctx context.Context, workspaceDir, curBranch, remote string) (gone map[string]bool, merged map[string]bool) {
	gone = make(map[string]bool)
	merged = make(map[string]bool)
	defaultBranch := detectDefaultBranch(ctx, workspaceDir, remote)

	skip := func(b string) bool {
		return b == "" || b == curBranch || isDefaultBranch(b, defaultBranch)
	}

	if trackOut, err := runGit(ctx, workspaceDir, "for-each-ref", "--format=%(refname:short)\t%(upstream:track)", "refs/heads"); err == nil {
		for _, line := range strings.Split(trackOut, "\n") {
			b, tr, ok := strings.Cut(line, "\t")
			if !ok {
				continue
			}
			branch := strings.TrimSpace(b)
			if skip(branch) {
				continue
			}
			if strings.TrimSpace(tr) == "[gone]" {
				gone[branch] = true
			}
		}
	}

	candidates := make([]string, 0, 6)
	if remote != "" {
		if defaultBranch != "" {
			candidates = append(candidates, "refs/remotes/"+remote+"/"+defaultBranch)
		}
		candidates = append(candidates, "refs/remotes/"+remote+"/main", "refs/remotes/"+remote+"/master")
	}
	if defaultBranch != "" {
		candidates = append(candidates, "refs/heads/"+defaultBranch)
	}
	candidates = append(candidates, "refs/heads/main", "refs/heads/master")

	baseRef := ""
	for _, ref := range candidates {
		if _, err := runGit(ctx, workspaceDir, "show-ref", "--verify", "--quiet", ref); err == nil {
			baseRef = ref
			break
		}
	}
	if baseRef != "" {
		if mergedOut, err := runGit(ctx, workspaceDir, "for-each-ref", "--format=%(refname:short)", "--merged="+baseRef, "refs/heads"); err == nil {
			for _, line := range strings.Split(mergedOut, "\n") {
				branch := strings.TrimSpace(line)
				if skip(branch) {
					continue
				}
				merged[branch] = true
			}
		}
	}

	return gone, merged
}

// GitDeleteBranch deletes a local branch. When force is false it uses -d so Git
// refuses to delete unmerged branches; when force is true it uses -D.
func GitDeleteBranch(ctx context.Context, workspaceDir, branch string, force bool) error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return errors.New("workspace is not inside a Git repository")
	}
	name, err := ValidateBranchName(ctx, workspaceDir, branch)
	if err != nil {
		return err
	}
	if cur, curErr := runGit(ctx, workspaceDir, "symbolic-ref", "--short", "HEAD"); curErr == nil && strings.TrimSpace(cur) == name {
		return fmt.Errorf("cannot delete the currently checked-out branch %q", name)
	}
	if _, err := runGit(ctx, workspaceDir, "show-ref", "--verify", "--quiet", "refs/heads/"+name); err != nil {
		return fmt.Errorf("local branch %q not found", name)
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err = runGit(ctx, workspaceDir, "branch", flag, name)
	return err
}

// GitPruneBranches fetches with --prune (when a remote is configured) and
// deletes local branches whose upstream is [gone] (-D, to handle squash-merged
// PRs) or that are already merged into the default branch (-d).
func GitPruneBranches(ctx context.Context, workspaceDir string) (GitPruneResult, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return GitPruneResult{Deleted: []string{}}, errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return GitPruneResult{Deleted: []string{}}, errors.New("workspace is not inside a Git repository")
	}
	st, err := GetGitStatus(ctx, workspaceDir)
	if err != nil {
		return GitPruneResult{Deleted: []string{}}, err
	}
	if st.HasRemote {
		_, _ = runGit(ctx, workspaceDir, "fetch", "--quiet", "--prune")
	}
	remote, _ := firstRemote(ctx, workspaceDir)
	gone, merged := findPrunableBranches(ctx, workspaceDir, st.Branch, remote)

	unionSet := make(map[string]bool, len(gone)+len(merged))
	for b := range gone {
		unionSet[b] = true
	}
	for b := range merged {
		unionSet[b] = true
	}
	targets := make([]string, 0, len(unionSet))
	for b := range unionSet {
		targets = append(targets, b)
	}
	sort.Strings(targets)

	deleted := make([]string, 0, len(targets))
	for _, b := range targets {
		flag := "-d"
		if gone[b] {
			flag = "-D"
		}
		if _, err := runGit(ctx, workspaceDir, "branch", flag, b); err == nil {
			deleted = append(deleted, b)
		}
	}

	refreshed, err := GetGitStatus(ctx, workspaceDir)
	if err != nil {
		return GitPruneResult{Deleted: deleted}, err
	}
	return GitPruneResult{Deleted: deleted, Status: refreshed}, nil
}

const maxDiffBytes = 200 * 1024

// GitFileDiff returns a unified diff for a workspace-relative file path.
// For untracked/new files (or before the first commit), it synthesizes a "+" diff.
func GitFileDiff(ctx context.Context, workspaceDir, relPath string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git is not installed or not found on PATH")
	}
	if _, err := runGit(ctx, workspaceDir, "rev-parse", "--show-toplevel"); err != nil {
		return "", errors.New("workspace is not inside a Git repository")
	}
	full, gitPath, err := resolveWorkspaceRelPath(workspaceDir, relPath)
	if err != nil {
		return "", err
	}

	tracked := false
	if hasHeadCommit(ctx, workspaceDir) {
		if _, lsErr := runGit(ctx, workspaceDir, "ls-files", "--error-unmatch", "--", gitPath); lsErr == nil {
			tracked = true
		}
	}

	if tracked {
		out, err := runGit(ctx, workspaceDir, "diff", "--no-color", "HEAD", "--", gitPath)
		if err != nil {
			return "", err
		}
		if len(out) > maxDiffBytes {
			return out[:maxDiffBytes] + "\n... (diff truncated)\n", nil
		}
		if strings.TrimSpace(out) != "" {
			return out, nil
		}
		return "", nil
	}

	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxDiffBytes+1))
	if err != nil {
		return "", err
	}
	truncated := len(data) > maxDiffBytes
	if truncated {
		data = data[:maxDiffBytes]
	}

	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	if content == "" {
		return fmt.Sprintf("--- /dev/null\n+++ b/%s\n@@ -0,0 +0,0 @@\n", gitPath), nil
	}
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", gitPath, len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if truncated {
		b.WriteString("\n... (diff truncated)\n")
	}
	return b.String(), nil
}
