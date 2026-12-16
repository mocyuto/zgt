package cmd

import (
	"path/filepath"
	"testing"

	"github.com/mocyuto/zgt/internal/state"
)

func TestWorktreeName(t *testing.T) {
	tmpDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(tmpDir, "myapp")
	addedPath := filepath.Join(tmpDir, "myapp-feat")
	otherPath := filepath.Join(tmpDir, "manual-wt")

	oldProjects := state.AppState.Projects
	state.AppState.Projects = map[string]state.ProjectState{}
	defer func() { state.AppState.Projects = oldProjects }()
	state.SetBranch("myapp", addedPath, "feat/login")
	state.SetBranch("myapp", mainPath, "main")

	cases := []struct {
		name   string
		path   string
		isMain bool
		want   string
	}{
		{"main worktree takes precedence over recorded name", mainPath, true, "(main)"},
		{"created by zgt add", addedPath, false, "feat/login"},
		{"not managed by zgt", otherPath, false, "manual-wt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := worktreeName(c.path, c.isMain); got != c.want {
				t.Errorf("worktreeName(%q, %v) = %q; want %q", c.path, c.isMain, got, c.want)
			}
		})
	}
}

func TestListCmdPathFlag(t *testing.T) {
	f := listCmd.Flags().Lookup("path")
	if f == nil {
		t.Fatal("--path flag not registered")
	}
	if f.Shorthand != "p" || f.DefValue != "false" {
		t.Errorf("unexpected flag definition: shorthand=%q default=%q", f.Shorthand, f.DefValue)
	}
}
