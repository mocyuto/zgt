package zcontext

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mocyuto/zgt/internal/state"
)

func TestNewWithProfileUsesOriginalBranch(t *testing.T) {
	tmpDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wtPath := filepath.Join(tmpDir, "repo-hoge")

	state.AppState.Projects = map[string]state.ProjectState{
		"repo": {Worktrees: map[string]*state.WorktreeState{
			wtPath: {Branch: "hoge"},
		}},
	}
	defer func() { state.AppState.Projects = nil }()

	// 作成時ブランチを優先
	ctx := NewWithProfile(wtPath, "fuga", "")
	if ctx.Branch != "hoge" || ctx.TargetBranch != "hoge" {
		t.Errorf("Branch=%q TargetBranch=%q, want hoge", ctx.Branch, ctx.TargetBranch)
	}

	// 記録なしは引数のまま
	ctx = NewWithProfile(filepath.Join(tmpDir, "other"), "fuga", "")
	if ctx.TargetBranch != "fuga" {
		t.Errorf("TargetBranch=%q, want fuga", ctx.TargetBranch)
	}

	// 管理worktree内のネストworktreeは親のブランチを使わない
	ctx = NewWithProfile(filepath.Join(wtPath, ".worktrees", "x"), "x", "")
	if ctx.TargetBranch != "x" {
		t.Errorf("nested TargetBranch=%q, want x", ctx.TargetBranch)
	}
}

func TestNewWithProfileName(t *testing.T) {
	tmpDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mainRoot := filepath.Join(tmpDir, "repo")
	added := filepath.Join(tmpDir, "repo-feat")
	manual := filepath.Join(tmpDir, "manual-dir")

	git := func(args ...string) {
		t.Helper()
		base := []string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}
		if out, err := exec.Command("git", append(base, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "trunk", mainRoot)
	git("-C", mainRoot, "commit", "--allow-empty", "-m", "init")
	git("-C", mainRoot, "worktree", "add", "-b", "switched", added)
	git("-C", mainRoot, "worktree", "add", "--detach", manual)

	subDir := filepath.Join(added, "sub")
	mainSubDir := filepath.Join(mainRoot, "sub")
	for _, d := range []string{subDir, mainSubDir} {
		if err := os.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	state.AppState.Projects = map[string]state.ProjectState{
		"repo": {Worktrees: map[string]*state.WorktreeState{
			added: {Branch: "feat/a"},
		}},
	}
	defer func() { state.AppState.Projects = nil }()

	tests := []struct {
		name, cwd, path, branch, want string
	}{
		{"main worktree", mainRoot, mainRoot, "", "main"},
		{"main worktree subdirectory", mainSubDir, mainSubDir, "", "main"},
		{"main worktree from linked worktree", added, mainRoot, "trunk", "main"},
		{"zgt add worktree", mainRoot, added, "switched", "feat/a"},
		{"zgt add worktree subdirectory", subDir, subDir, "", "feat/a"},
		{"manually added detached worktree", mainRoot, manual, "", "manual-dir"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(tt.cwd)
			if got := NewWithProfile(tt.path, tt.branch, "").Name; got != tt.want {
				t.Errorf("Name=%q, want %q", got, tt.want)
			}
		})
	}
}

func TestWorktreeNamePathCaseMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	actual := filepath.Join(tmpDir, "wt")
	if out, err := exec.Command("git", "init", actual).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	given := filepath.Join(tmpDir, "WT")
	if _, err := os.Stat(given); err != nil {
		t.Skip("case-sensitive filesystem")
	}

	state.AppState.Projects = map[string]state.ProjectState{
		"repo": {Worktrees: map[string]*state.WorktreeState{
			state.NormalizePath(given): {Branch: "feat"},
		}},
	}
	defer func() { state.AppState.Projects = nil }()

	if got := worktreeName(given, "/other"); got != "feat" {
		t.Errorf("worktreeName=%q, want feat", got)
	}
}
