package vault

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initLocalGitRepo(t *testing.T, dir string, populate func(dir string)) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	populate(dir)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}
	run("init")
	run("add", ".")
	run("commit", "-m", "initial")
}

func TestValidateGitURLAndRepoName(t *testing.T) {
	valid := []string{
		"https://github.com/org/repo.git",
		"git@github.com:org/repo.git",
		"file:///tmp/my-repo",
	}
	for _, u := range valid {
		if _, err := ValidateGitURL(u); err != nil {
			t.Fatalf("expected %q to be valid, got %v", u, err)
		}
	}
	invalid := []string{"", "   ", "--upload-pack=sh", "https://example.com/a b.git", "https://example.com/a\nb"}
	for _, u := range invalid {
		if _, err := ValidateGitURL(u); err == nil {
			t.Fatalf("expected %q to be invalid", u)
		}
	}

	cases := map[string]string{
		"https://github.com/org/my-api.git": "my-api",
		"https://github.com/org/my-api/":    "my-api",
		"git@github.com:org/Billing.git":    "billing",
		"/tmp/repos/sample":                 "sample",
	}
	for in, want := range cases {
		if got := RepoNameFromURL(in); got != want {
			t.Fatalf("RepoNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCloneWorkspaceRepoScenarios(t *testing.T) {
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	// 1. Dedicated workspace repo cloned into a fresh path -> discovers root.
	rootRepo := filepath.Join(t.TempDir(), "root-ws.git")
	initLocalGitRepo(t, rootRepo, func(dir string) {
		if _, err := InitWorkspace(dir, "RootWS", "pw1", ks); err != nil {
			t.Fatalf("InitWorkspace: %v", err)
		}
	})
	dest1 := filepath.Join(t.TempDir(), "cloned-root")
	cloned1, ws1, err := CloneWorkspaceRepo(context.Background(), rootRepo, dest1)
	if err != nil {
		t.Fatalf("CloneWorkspaceRepo root: %v", err)
	}
	if cloned1 != dest1 || len(ws1) != 1 || ws1[0] != dest1 {
		t.Fatalf("unexpected root clone result: dir=%q ws=%v", cloned1, ws1)
	}

	// 2. Subfolder workspace cloned into existing non-empty parent dir -> clones into <parent>/<repoName>.
	subRepo := filepath.Join(t.TempDir(), "service-repo")
	initLocalGitRepo(t, subRepo, func(dir string) {
		wsDir := filepath.Join(dir, "api", "pendulum")
		if _, err := InitWorkspace(wsDir, "SubWS", "pw1", ks); err != nil {
			t.Fatalf("InitWorkspace sub: %v", err)
		}
	})
	parent2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(parent2, "existing.txt"), []byte("hi"), 0o644)
	cloned2, ws2, err := CloneWorkspaceRepo(context.Background(), subRepo, parent2)
	if err != nil {
		t.Fatalf("CloneWorkspaceRepo sub: %v", err)
	}
	wantCloned2 := filepath.Join(parent2, "service-repo")
	wantWS2 := filepath.Join(wantCloned2, "api", "pendulum")
	if cloned2 != wantCloned2 || len(ws2) != 1 || ws2[0] != wantWS2 {
		t.Fatalf("unexpected sub clone result: dir=%q ws=%v (want dir=%q ws=%q)", cloned2, ws2, wantCloned2, wantWS2)
	}

	// 3. Monorepo with 2 workspaces -> sorted list.
	monoRepo := filepath.Join(t.TempDir(), "mono")
	initLocalGitRepo(t, monoRepo, func(dir string) {
		if _, err := InitWorkspace(filepath.Join(dir, "b-ws"), "B", "pw1", ks); err != nil {
			t.Fatalf("InitWorkspace b: %v", err)
		}
		if _, err := InitWorkspace(filepath.Join(dir, "a-ws"), "A", "pw1", ks); err != nil {
			t.Fatalf("InitWorkspace a: %v", err)
		}
	})
	dest3 := filepath.Join(t.TempDir(), "cloned-mono")
	cloned3, ws3, err := CloneWorkspaceRepo(context.Background(), monoRepo, dest3)
	if err != nil {
		t.Fatalf("CloneWorkspaceRepo mono: %v", err)
	}
	if len(ws3) != 2 || ws3[0] != filepath.Join(cloned3, "a-ws") || ws3[1] != filepath.Join(cloned3, "b-ws") {
		t.Fatalf("expected sorted mono workspaces, got %v", ws3)
	}

	// 4. Repo with no Pendulum workspace -> returns empty list without deleting repo.
	emptyRepo := filepath.Join(t.TempDir(), "plain")
	initLocalGitRepo(t, emptyRepo, func(dir string) {
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("plain"), 0o644)
	})
	dest4 := filepath.Join(t.TempDir(), "cloned-plain")
	cloned4, ws4, err := CloneWorkspaceRepo(context.Background(), emptyRepo, dest4)
	if err != nil {
		t.Fatalf("CloneWorkspaceRepo plain: %v", err)
	}
	if len(ws4) != 0 {
		t.Fatalf("expected 0 workspaces, got %v", ws4)
	}
	if _, err := os.Stat(filepath.Join(cloned4, "README.md")); err != nil {
		t.Fatalf("expected cloned plain repo preserved, err=%v", err)
	}
}

func runGitTestCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %s (%v)", args, dir, string(out), err)
	}
	return string(out)
}

func TestGitStatusPullCommitAndPush(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	// 1. Non-git directory returns IsRepo=false.
	nonGit := t.TempDir()
	st, err := GetGitStatus(ctx, nonGit)
	if err != nil || st.IsRepo {
		t.Fatalf("expected IsRepo=false for plain dir, got %+v (err=%v)", st, err)
	}

	// 2. Empty bare remote + cloneA -> init workspace -> first commit & push (-u origin HEAD).
	bare := filepath.Join(t.TempDir(), "remote.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatalf("mkdir bare: %v", err)
	}
	runGitTestCmd(t, bare, "init", "--bare")

	cloneA := filepath.Join(t.TempDir(), "cloneA")
	runGitTestCmd(t, filepath.Dir(cloneA), "clone", bare, cloneA)
	runGitTestCmd(t, cloneA, "config", "user.name", "Test")
	runGitTestCmd(t, cloneA, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(cloneA, "TeamWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace cloneA: %v", err)
	}

	st, err = GetGitStatus(ctx, cloneA)
	if err != nil || !st.IsRepo || !st.HasRemote || len(st.Changes) == 0 {
		t.Fatalf("expected repo with remote and uncommitted files, got %+v (err=%v)", st, err)
	}
	if _, err := GitCommitAndPush(ctx, cloneA, ""); err == nil {
		t.Fatal("expected empty commit message to fail")
	}
	if msg, err := GitCommitAndPush(ctx, cloneA, "Initial workspace"); err != nil {
		t.Fatalf("initial GitCommitAndPush: %v (msg=%q)", err, msg)
	}
	stAfter, err := GetGitStatus(ctx, cloneA)
	if err != nil || len(stAfter.Changes) != 0 || stAfter.Ahead != 0 {
		t.Fatalf("expected clean synced status after push, got %+v (err=%v)", stAfter, err)
	}

	// 3. Subfolder workspace: commit & push commits ONLY workspace files, leaving unrelated code untouched.
	projectBare := filepath.Join(t.TempDir(), "project.git")
	_ = os.MkdirAll(projectBare, 0o755)
	runGitTestCmd(t, projectBare, "init", "--bare")

	projA := filepath.Join(t.TempDir(), "projA")
	runGitTestCmd(t, filepath.Dir(projA), "clone", projectBare, projA)
	runGitTestCmd(t, projA, "config", "user.name", "Test")
	runGitTestCmd(t, projA, "config", "user.email", "test@example.com")

	_ = os.WriteFile(filepath.Join(projA, "app.go"), []byte("package main\n"), 0o644)
	wsA := filepath.Join(projA, "api", "pendulum")
	if _, err := InitWorkspace(wsA, "SubAPI", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace wsA: %v", err)
	}
	runGitTestCmd(t, projA, "add", ".")
	runGitTestCmd(t, projA, "commit", "-m", "initial")
	runGitTestCmd(t, projA, "push", "-u", "origin", "HEAD")

	// Modify both unrelated app.go and a workspace request.
	_ = os.WriteFile(filepath.Join(projA, "app.go"), []byte("package main // dirty\n"), 0o644)
	if err := SaveRequest(wsA, Request{ID: "r1", Name: "Health", Method: "GET", URL: "https://example.com/health"}, ks); err != nil {
		t.Fatalf("SaveRequest r1: %v", err)
	}

	wsSt, err := GetGitStatus(ctx, wsA)
	if err != nil || len(wsSt.Changes) != 1 || wsSt.Changes[0].Path != "requests/r1.json" {
		t.Fatalf("expected only requests/r1.json in workspace status, got %+v (err=%v)", wsSt, err)
	}
	if _, err := GitCommitAndPush(ctx, wsA, "Add health request"); err != nil {
		t.Fatalf("subfolder GitCommitAndPush: %v", err)
	}

	// Unrelated app.go must still be modified and unstaged.
	rootDiff := runGitTestCmd(t, projA, "status", "--porcelain")
	if !strings.Contains(rootDiff, " M app.go") {
		t.Fatalf("expected unrelated app.go to remain unstaged/modified, got:\n%s", rootDiff)
	}

	// 4. cloneB pulls and receives requests/r1.json.
	projB := filepath.Join(t.TempDir(), "projB")
	runGitTestCmd(t, filepath.Dir(projB), "clone", projectBare, projB)
	wsB := filepath.Join(projB, "api", "pendulum")
	if err := os.Remove(filepath.Join(wsB, "requests", "r1.json")); err != nil {
		t.Fatalf("remove r1 in projB setup: %v", err)
	}
	// Reset projB back one commit so GitPull actually fetches and merges r1.json.
	runGitTestCmd(t, projB, "reset", "--hard", "HEAD~1")
	if _, err := GitPull(ctx, wsB); err != nil {
		t.Fatalf("GitPull wsB: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wsB, "requests", "r1.json")); err != nil {
		t.Fatalf("expected requests/r1.json after GitPull, err=%v", err)
	}

	// 5. GitFetch detects remote commits (Behind=1) without modifying working tree.
	if err := SaveRequest(wsA, Request{ID: "r2", Name: "Ping", Method: "GET", URL: "https://example.com/ping"}, ks); err != nil {
		t.Fatalf("SaveRequest r2: %v", err)
	}
	if _, err := GitCommitAndPush(ctx, wsA, "Add ping request"); err != nil {
		t.Fatalf("GitCommitAndPush r2: %v", err)
	}
	beforeFetch, err := GetGitStatus(ctx, wsB)
	if err != nil || beforeFetch.Behind != 0 {
		t.Fatalf("expected Behind=0 before fetch, got %+v (err=%v)", beforeFetch, err)
	}
	afterFetch, err := GitFetch(ctx, wsB)
	if err != nil || afterFetch.Behind != 1 {
		t.Fatalf("expected Behind=1 after GitFetch, got %+v (err=%v)", afterFetch, err)
	}
	if _, err := os.Stat(filepath.Join(wsB, "requests", "r2.json")); !os.IsNotExist(err) {
		t.Fatalf("expected GitFetch not to modify working tree, err=%v", err)
	}
}

func TestGitBranchesCreateAndSwitch(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	bare := filepath.Join(t.TempDir(), "branch-remote.git")
	_ = os.MkdirAll(bare, 0o755)
	runGitTestCmd(t, bare, "init", "--bare")

	cloneA := filepath.Join(t.TempDir(), "branchA")
	runGitTestCmd(t, filepath.Dir(cloneA), "clone", bare, cloneA)
	runGitTestCmd(t, cloneA, "config", "user.name", "Test")
	runGitTestCmd(t, cloneA, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(cloneA, "BranchWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if _, err := GitCommitAndPush(ctx, cloneA, "Initial"); err != nil {
		t.Fatalf("initial push: %v", err)
	}
	baseStatus, err := GetGitStatus(ctx, cloneA)
	if err != nil || baseStatus.Branch == "" {
		t.Fatalf("expected base branch, got %+v (err=%v)", baseStatus, err)
	}
	baseBranch := baseStatus.Branch

	// Invalid branch names rejected.
	for _, bad := range []string{"", "  ", "--bad", "foo..bar", "has space"} {
		if err := GitCreateBranch(ctx, cloneA, bad); err == nil {
			t.Fatalf("expected invalid branch %q to fail", bad)
		}
	}

	// Create feature branch, reject duplicate, push feature branch.
	if err := GitCreateBranch(ctx, cloneA, "feat/payments"); err != nil {
		t.Fatalf("GitCreateBranch: %v", err)
	}
	if err := GitCreateBranch(ctx, cloneA, "feat/payments"); err == nil {
		t.Fatal("expected duplicate branch creation to fail")
	}
	if err := SaveRequest(cloneA, Request{ID: "pay1", Name: "Pay", Method: "POST", URL: "https://example.com/pay"}, ks); err != nil {
		t.Fatalf("SaveRequest pay1: %v", err)
	}
	if _, err := GitCommitAndPush(ctx, cloneA, "Add pay request"); err != nil {
		t.Fatalf("push feature branch: %v", err)
	}

	// Switch back to baseBranch -> pay1.json should disappear.
	if err := GitSwitchBranch(ctx, cloneA, baseBranch); err != nil {
		t.Fatalf("GitSwitchBranch back: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cloneA, "requests", "pay1.json")); !os.IsNotExist(err) {
		t.Fatalf("expected pay1.json absent on %s", baseBranch)
	}

	// Clone B fetches, sees feat/payments in Branches (no origin/HEAD), and checks out remote-only branch.
	cloneB := filepath.Join(t.TempDir(), "branchB")
	runGitTestCmd(t, filepath.Dir(cloneB), "clone", bare, cloneB)
	stB, err := GetGitStatus(ctx, cloneB)
	if err != nil {
		t.Fatalf("GetGitStatus B: %v", err)
	}
	var sawFeat, sawHead bool
	for _, b := range stB.Branches {
		if b == "feat/payments" {
			sawFeat = true
		}
		if strings.HasSuffix(b, "HEAD") {
			sawHead = true
		}
	}
	if !sawFeat || sawHead {
		t.Fatalf("unexpected branches list in cloneB: %v", stB.Branches)
	}
	if err := GitSwitchBranch(ctx, cloneB, "feat/payments"); err != nil {
		t.Fatalf("GitSwitchBranch remote-only: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cloneB, "requests", "pay1.json")); err != nil {
		t.Fatalf("expected pay1.json present after remote branch checkout, err=%v", err)
	}
}

func TestGitFileDiff(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	dir := t.TempDir()
	runGitTestCmd(t, dir, "init")
	runGitTestCmd(t, dir, "config", "user.name", "Test")
	runGitTestCmd(t, dir, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(dir, "DiffWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	// Reject path traversal and absolute paths.
	if _, err := GitFileDiff(ctx, dir, "../outside.txt"); err == nil {
		t.Fatal("expected traversal path to fail")
	}
	if _, err := GitFileDiff(ctx, dir, "/etc/passwd"); err == nil {
		t.Fatal("expected absolute path to fail")
	}

	// Untracked new request file -> synthetic "+" diff.
	req := Request{ID: "d1", Name: "Old Name", Method: "GET", URL: "https://example.com/old"}
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest d1: %v", err)
	}
	newDiff, err := GitFileDiff(ctx, dir, "requests/d1.json")
	if err != nil {
		t.Fatalf("GitFileDiff new: %v", err)
	}
	if !strings.Contains(newDiff, "--- /dev/null") || !strings.Contains(newDiff, `+"name": "Old Name"`) && !strings.Contains(newDiff, `+  "name": "Old Name"`) {
		t.Fatalf("unexpected untracked diff:\n%s", newDiff)
	}

	// Commit, then modify -> unified "-" / "+" diff.
	runGitTestCmd(t, dir, "add", ".")
	runGitTestCmd(t, dir, "commit", "-m", "init")

	req.Name = "New Name"
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest d1 modified: %v", err)
	}
	modDiff, err := GitFileDiff(ctx, dir, "requests/d1.json")
	if err != nil {
		t.Fatalf("GitFileDiff modified: %v", err)
	}
	if !strings.Contains(modDiff, `-  "name": "Old Name"`) || !strings.Contains(modDiff, `+  "name": "New Name"`) {
		t.Fatalf("unexpected modified diff:\n%s", modDiff)
	}

	// Delete tracked file -> unified "-" diff.
	if err := os.Remove(filepath.Join(dir, "requests", "d1.json")); err != nil {
		t.Fatalf("remove d1: %v", err)
	}
	delDiff, err := GitFileDiff(ctx, dir, "requests/d1.json")
	if err != nil {
		t.Fatalf("GitFileDiff deleted: %v", err)
	}
	if !strings.Contains(delDiff, `-  "name": "Old Name"`) {
		t.Fatalf("unexpected deleted diff:\n%s", delDiff)
	}
}

func TestBuildPRURL(t *testing.T) {
	cases := []struct {
		remote string
		branch string
		want   string
	}{
		{"https://github.com/org/repo.git", "feat/login", "https://github.com/org/repo/pull/new/feat/login"},
		{"git@github.com:org/repo.git", "fix/bug 1", "https://github.com/org/repo/pull/new/fix/bug%201"},
		{"ssh://git@github.com/org/repo", "feat/ssh", "https://github.com/org/repo/pull/new/feat/ssh"},
		{"https://gitlab.com/group/sub/repo.git", "feat/mr", "https://gitlab.com/group/sub/repo/-/merge_requests/new?merge_request[source_branch]=feat%2Fmr"},
		{"git@bitbucket.org:org/repo.git", "feat/bb", "https://bitbucket.org/org/repo/pull-requests/new?source=feat%2Fbb"},
		{"https://example.com/org/repo.git", "feat/custom", ""},
		{"https://github.com/org/repo.git", "HEAD", ""},
		{"https://github.com/org/repo.git", "", ""},
		{"/tmp/local-bare.git", "feat/local", ""},
	}
	for _, tc := range cases {
		if got := BuildPRURL(tc.remote, tc.branch); got != tc.want {
			t.Fatalf("BuildPRURL(%q, %q) = %q, want %q", tc.remote, tc.branch, got, tc.want)
		}
	}

	titleCases := []struct {
		remote string
		branch string
		title  string
		want   string
	}{
		{
			"https://github.com/org/repo.git",
			"pendulum/add-auth",
			"\nAdd auth header\n\nDetails ignored",
			"https://github.com/org/repo/compare/pendulum/add-auth?expand=1&title=Add+auth+header",
		},
		{
			"https://gitlab.com/group/sub/repo.git",
			"feat/mr",
			"Update API",
			"https://gitlab.com/group/sub/repo/-/merge_requests/new?merge_request[source_branch]=feat%2Fmr&merge_request[title]=Update+API",
		},
		{
			"git@bitbucket.org:org/repo.git",
			"feat/bb",
			"Fix route",
			"https://bitbucket.org/org/repo/pull-requests/new?source=feat%2Fbb&title=Fix+route",
		},
	}
	for _, tc := range titleCases {
		if got := BuildPRURLWithTitle(tc.remote, tc.branch, tc.title); got != tc.want {
			t.Fatalf("BuildPRURLWithTitle(%q, %q, %q) = %q, want %q", tc.remote, tc.branch, tc.title, got, tc.want)
		}
	}
}

func TestGitDiscardFile(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	dir := t.TempDir()
	runGitTestCmd(t, dir, "init")
	runGitTestCmd(t, dir, "config", "user.name", "Test")
	runGitTestCmd(t, dir, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(dir, "DiscardWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	req := Request{ID: "r1", Name: "Orig", Method: "GET", URL: "https://example.com"}
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}
	runGitTestCmd(t, dir, "add", ".")
	runGitTestCmd(t, dir, "commit", "-m", "init")

	// Reject traversal & absolute paths.
	if err := GitDiscardFile(ctx, dir, "../outside.txt"); err == nil {
		t.Fatal("expected traversal path to fail")
	}
	if err := GitDiscardFile(ctx, dir, "/etc/passwd"); err == nil {
		t.Fatal("expected absolute path to fail")
	}

	// Discard modified tracked file restores original content.
	req.Name = "Changed"
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest modified: %v", err)
	}
	if err := GitDiscardFile(ctx, dir, "requests/r1.json"); err != nil {
		t.Fatalf("GitDiscardFile modified: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "requests", "r1.json"))
	if err != nil || !strings.Contains(string(data), `"name": "Orig"`) {
		t.Fatalf("expected modified file restored, err=%v data=%s", err, string(data))
	}

	// Discard deleted tracked file restores it.
	if err := os.Remove(filepath.Join(dir, "requests", "r1.json")); err != nil {
		t.Fatalf("remove r1: %v", err)
	}
	if err := GitDiscardFile(ctx, dir, "requests/r1.json"); err != nil {
		t.Fatalf("GitDiscardFile deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "requests", "r1.json")); err != nil {
		t.Fatalf("expected deleted file restored, err=%v", err)
	}

	// Discard untracked file removes it.
	if err := SaveRequest(dir, Request{ID: "r2", Name: "New", Method: "GET", URL: "https://example.com"}, ks); err != nil {
		t.Fatalf("SaveRequest r2: %v", err)
	}
	if err := GitDiscardFile(ctx, dir, "requests/r2.json"); err != nil {
		t.Fatalf("GitDiscardFile untracked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "requests", "r2.json")); !os.IsNotExist(err) {
		t.Fatalf("expected untracked file removed, err=%v", err)
	}

	// Discard staged-only new file unstages and removes it.
	if err := SaveRequest(dir, Request{ID: "r3", Name: "Staged", Method: "GET", URL: "https://example.com"}, ks); err != nil {
		t.Fatalf("SaveRequest r3: %v", err)
	}
	runGitTestCmd(t, dir, "add", "requests/r3.json")
	if err := GitDiscardFile(ctx, dir, "requests/r3.json"); err != nil {
		t.Fatalf("GitDiscardFile staged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "requests", "r3.json")); !os.IsNotExist(err) {
		t.Fatalf("expected staged-only file removed, err=%v", err)
	}
}

func TestGitDiscardFileInSubdirectory(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	repoRoot := t.TempDir()
	runGitTestCmd(t, repoRoot, "init")
	runGitTestCmd(t, repoRoot, "config", "user.name", "Test")
	runGitTestCmd(t, repoRoot, "config", "user.email", "test@example.com")

	wsDir := filepath.Join(repoRoot, "services", "billing-api")
	if _, err := InitWorkspace(wsDir, "SubdirWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	req := Request{ID: "r1", Name: "Orig", Method: "GET", URL: "https://example.com"}
	if err := SaveRequest(wsDir, req, ks); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}
	runGitTestCmd(t, repoRoot, "add", ".")
	runGitTestCmd(t, repoRoot, "commit", "-m", "init subdir workspace")

	// Modify tracked file in subdirectory workspace and discard it.
	req.Name = "Changed"
	if err := SaveRequest(wsDir, req, ks); err != nil {
		t.Fatalf("SaveRequest modified: %v", err)
	}
	if err := GitDiscardFile(ctx, wsDir, "requests/r1.json"); err != nil {
		t.Fatalf("GitDiscardFile in subdir: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(wsDir, "requests", "r1.json"))
	if err != nil {
		t.Fatalf("expected tracked file in subdir to be restored (not deleted): %v", err)
	}
	if !strings.Contains(string(data), `"name": "Orig"`) {
		t.Fatalf("expected original content restored, got:\n%s", string(data))
	}
}

func TestGitCommitAndPushWithOptions(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	bare := filepath.Join(t.TempDir(), "opts-remote.git")
	_ = os.MkdirAll(bare, 0o755)
	runGitTestCmd(t, bare, "init", "--bare")

	clone := filepath.Join(t.TempDir(), "optsClone")
	runGitTestCmd(t, filepath.Dir(clone), "clone", bare, clone)
	runGitTestCmd(t, clone, "config", "user.name", "Test")
	runGitTestCmd(t, clone, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(clone, "OptsWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	resInit, err := GitCommitAndPushWithOptions(ctx, clone, "Initial", nil, "")
	if err != nil {
		t.Fatalf("initial commit: %v", err)
	}
	if resInit.PRURL != "" {
		t.Fatalf("expected empty PRURL for local bare remote, got %q", resInit.PRURL)
	}

	// Selective commit: create r1 and r2, commit only r1 on a new branch.
	if err := SaveRequest(clone, Request{ID: "r1", Name: "One", Method: "GET", URL: "https://example.com/1"}, ks); err != nil {
		t.Fatalf("SaveRequest r1: %v", err)
	}
	if err := SaveRequest(clone, Request{ID: "r2", Name: "Two", Method: "GET", URL: "https://example.com/2"}, ks); err != nil {
		t.Fatalf("SaveRequest r2: %v", err)
	}

	// Empty message fails without switching branch.
	startBranch := resInit.Branch
	if _, err := GitCommitAndPushWithOptions(ctx, clone, "  ", []string{"requests/r1.json"}, "feat/should-not-create"); err == nil {
		t.Fatal("expected empty message to fail")
	}
	stCheck, _ := GetGitStatus(ctx, clone)
	if stCheck.Branch != startBranch {
		t.Fatalf("expected branch unchanged after failed validation, got %q (want %q)", stCheck.Branch, startBranch)
	}

	resSel, err := GitCommitAndPushWithOptions(ctx, clone, "Add r1", []string{"requests/r1.json"}, "feat/add-r1")
	if err != nil {
		t.Fatalf("selective commit+branch: %v", err)
	}
	if resSel.Branch != "feat/add-r1" {
		t.Fatalf("expected branch feat/add-r1, got %q", resSel.Branch)
	}
	stAfter, err := GetGitStatus(ctx, clone)
	if err != nil {
		t.Fatalf("GetGitStatus after selective commit: %v", err)
	}
	if len(stAfter.Changes) != 1 || stAfter.Changes[0].Path != "requests/r2.json" {
		t.Fatalf("expected only requests/r2.json remaining uncommitted, got %+v", stAfter.Changes)
	}

	// Verify PRURL is computed from BuildPRURL on feature branch when remote is GitHub.
	if got := BuildPRURL("https://github.com/org/repo.git", resSel.Branch); got != "https://github.com/org/repo/pull/new/feat/add-r1" {
		t.Fatalf("unexpected PR URL: %q", got)
	}
	if !isDefaultBranch("main", "") || !isDefaultBranch("master", "") || !isDefaultBranch("trunk", "trunk") || isDefaultBranch("feat/add-r1", "main") {
		t.Fatal("unexpected isDefaultBranch result")
	}
}

func TestGitBranchDeleteAndPrune(t *testing.T) {
	ctx := context.Background()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	bare := filepath.Join(t.TempDir(), "prune-remote.git")
	_ = os.MkdirAll(bare, 0o755)
	runGitTestCmd(t, bare, "init", "--bare")

	clone := filepath.Join(t.TempDir(), "pruneClone")
	runGitTestCmd(t, filepath.Dir(clone), "clone", bare, clone)
	runGitTestCmd(t, clone, "config", "user.name", "Test")
	runGitTestCmd(t, clone, "config", "user.email", "test@example.com")

	if _, err := InitWorkspace(clone, "PruneWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	initRes, err := GitCommitAndPushWithOptions(ctx, clone, "Initial", nil, "")
	if err != nil {
		t.Fatalf("initial commit: %v", err)
	}
	baseBranch := initRes.Branch

	// Create a branch that will be deleted on remote (simulating squash-merged PR -> [gone]).
	if err := GitCreateBranch(ctx, clone, "feat/gone"); err != nil {
		t.Fatalf("create feat/gone: %v", err)
	}
	if err := SaveRequest(clone, Request{ID: "g1", Name: "Gone", Method: "GET", URL: "https://example.com/gone"}, ks); err != nil {
		t.Fatalf("SaveRequest g1: %v", err)
	}
	if _, err := GitCommitAndPush(ctx, clone, "Gone change"); err != nil {
		t.Fatalf("push feat/gone: %v", err)
	}
	if err := GitSwitchBranch(ctx, clone, baseBranch); err != nil {
		t.Fatalf("switch back: %v", err)
	}
	// Delete feat/gone on remote bare repo.
	runGitTestCmd(t, bare, "branch", "-D", "feat/gone")

	// Create a merged local branch pointing at baseBranch HEAD.
	if err := GitCreateBranch(ctx, clone, "feat/merged"); err != nil {
		t.Fatalf("create feat/merged: %v", err)
	}
	if err := GitSwitchBranch(ctx, clone, baseBranch); err != nil {
		t.Fatalf("switch back: %v", err)
	}

	// Create an unmerged active branch (no gone upstream) that must survive prune.
	if err := GitCreateBranch(ctx, clone, "feat/active"); err != nil {
		t.Fatalf("create feat/active: %v", err)
	}
	if err := SaveRequest(clone, Request{ID: "a1", Name: "Active", Method: "GET", URL: "https://example.com/active"}, ks); err != nil {
		t.Fatalf("SaveRequest a1: %v", err)
	}
	runGitTestCmd(t, clone, "add", ".")
	runGitTestCmd(t, clone, "commit", "-m", "Active unmerged")
	if err := GitSwitchBranch(ctx, clone, baseBranch); err != nil {
		t.Fatalf("switch back: %v", err)
	}

	// Create an unmerged throwaway branch to test GitDeleteBranch force=false vs force=true.
	if err := GitCreateBranch(ctx, clone, "feat/temp"); err != nil {
		t.Fatalf("create feat/temp: %v", err)
	}
	if err := SaveRequest(clone, Request{ID: "t1", Name: "Temp", Method: "GET", URL: "https://example.com/temp"}, ks); err != nil {
		t.Fatalf("SaveRequest t1: %v", err)
	}
	runGitTestCmd(t, clone, "add", ".")
	runGitTestCmd(t, clone, "commit", "-m", "Temp unmerged")
	if err := GitSwitchBranch(ctx, clone, baseBranch); err != nil {
		t.Fatalf("switch back: %v", err)
	}

	// GitFetch prunes stale remote ref for feat/gone and surfaces feat/gone + feat/merged as prunable.
	st, err := GitFetch(ctx, clone)
	if err != nil {
		t.Fatalf("GitFetch: %v", err)
	}
	if !containsString(st.PrunableBranches, "feat/gone") || !containsString(st.PrunableBranches, "feat/merged") {
		t.Fatalf("expected feat/gone and feat/merged in PrunableBranches, got %v", st.PrunableBranches)
	}
	if containsString(st.PrunableBranches, "feat/active") || containsString(st.PrunableBranches, baseBranch) {
		t.Fatalf("unexpected branch in PrunableBranches: %v", st.PrunableBranches)
	}
	// Remote-only ref origin/feat/gone must be pruned.
	if _, err := runGit(ctx, clone, "show-ref", "--verify", "--quiet", "refs/remotes/origin/feat/gone"); err == nil {
		t.Fatal("expected origin/feat/gone to be pruned")
	}

	// Cannot delete current branch.
	if err := GitDeleteBranch(ctx, clone, baseBranch, true); err == nil {
		t.Fatal("expected deleting current branch to fail")
	}
	// Unmerged branch fails safe delete, succeeds with force=true.
	if err := GitDeleteBranch(ctx, clone, "feat/temp", false); err == nil {
		t.Fatal("expected safe delete of unmerged feat/temp to fail")
	}
	if err := GitDeleteBranch(ctx, clone, "feat/temp", true); err != nil {
		t.Fatalf("expected force delete of feat/temp to succeed: %v", err)
	}

	// Prune removes feat/gone (using -D) and feat/merged (using -d), leaving baseBranch and feat/active.
	pruneRes, err := GitPruneBranches(ctx, clone)
	if err != nil {
		t.Fatalf("GitPruneBranches: %v", err)
	}
	if !containsString(pruneRes.Deleted, "feat/gone") || !containsString(pruneRes.Deleted, "feat/merged") || len(pruneRes.Deleted) != 2 {
		t.Fatalf("unexpected pruned branches: %v", pruneRes.Deleted)
	}
	if containsString(pruneRes.Status.LocalBranches, "feat/gone") || containsString(pruneRes.Status.LocalBranches, "feat/merged") {
		t.Fatalf("expected pruned branches gone from LocalBranches, got %v", pruneRes.Status.LocalBranches)
	}
	if !containsString(pruneRes.Status.LocalBranches, baseBranch) || !containsString(pruneRes.Status.LocalBranches, "feat/active") {
		t.Fatalf("expected %s and feat/active preserved, got %v", baseBranch, pruneRes.Status.LocalBranches)
	}
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func TestDetectWorkspaceGit(t *testing.T) {
	// 1. Plain non-git directory.
	plainDir := t.TempDir()
	if isRepo, branch := DetectWorkspaceGit(plainDir); isRepo || branch != "" {
		t.Fatalf("expected non-git dir, got isRepo=%v branch=%q", isRepo, branch)
	}

	// 2. Git repo root and nested subfolder.
	repo := t.TempDir()
	nested := filepath.Join(repo, "apis", "billing")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	if isRepo, branch := DetectWorkspaceGit(repo); !isRepo || branch != "main" {
		t.Fatalf("expected (true, main) at repo root, got (%v, %q)", isRepo, branch)
	}
	if isRepo, branch := DetectWorkspaceGit(nested); !isRepo || branch != "main" {
		t.Fatalf("expected (true, main) in nested dir, got (%v, %q)", isRepo, branch)
	}

	// 3. Worktree / submodule pointer file (.git as regular file).
	wt := t.TempDir()
	actualGitDir := filepath.Join(t.TempDir(), "real-git-dir")
	if err := os.MkdirAll(actualGitDir, 0o755); err != nil {
		t.Fatalf("mkdir real-git-dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(actualGitDir, "HEAD"), []byte("ref: refs/heads/feat/auth\n"), 0o644); err != nil {
		t.Fatalf("write real HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+actualGitDir+"\n"), 0o644); err != nil {
		t.Fatalf("write .git pointer: %v", err)
	}
	if isRepo, branch := DetectWorkspaceGit(wt); !isRepo || branch != "feat/auth" {
		t.Fatalf("expected (true, feat/auth) for pointer file, got (%v, %q)", isRepo, branch)
	}

	// 4. Detached HEAD returns short hash.
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("0123456789abcdef0123456789abcdef01234567\n"), 0o644); err != nil {
		t.Fatalf("write detached HEAD: %v", err)
	}
	if isRepo, branch := DetectWorkspaceGit(repo); !isRepo || branch != "0123456" {
		t.Fatalf("expected (true, 0123456) for detached HEAD, got (%v, %q)", isRepo, branch)
	}
}
