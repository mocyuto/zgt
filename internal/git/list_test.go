package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckLocalChangesAll(t *testing.T) {
	repoRoot, worktreePath, _ := setupWorktreeRepo(t)
	if err := os.WriteFile(filepath.Join(worktreePath, "dirty.txt"), []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")

	got := CheckLocalChangesAll([]string{repoRoot, worktreePath, missing})
	want := []bool{false, true, false}
	if len(got) != len(want) {
		t.Fatalf("len = %d; want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("result[%d] = %v; want %v", i, got[i], want[i])
		}
	}

	if got := CheckLocalChangesAll(nil); len(got) != 0 {
		t.Errorf("empty input returned %v", got)
	}
}
