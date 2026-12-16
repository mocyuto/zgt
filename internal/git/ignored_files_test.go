package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeTestFile creates a file with parent directories.
func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// setupIgnoredRepo creates a repo covering the layouts git reports differently with --directory.
func setupIgnoredRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := exec.Command("git", "-C", root, "init", "-q").Run(); err != nil {
		t.Skip("Skipping git-dependent test as git init failed")
	}

	writeTestFile(t, root, ".gitignore", ".env\nnode_modules/\nbuild/\ndist/\n*.log\n!keep.log\n")
	writeTestFile(t, root, "src/main.go", "package main")
	// 無視ディレクトリ内の追跡ファイル
	writeTestFile(t, root, "dist/tracked.txt", "tracked")
	if err := exec.Command("git", "-C", root, "add", "-f", ".gitignore", "src/main.go", "dist/tracked.txt").Run(); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "dist/untracked.txt", "untracked")

	// 否定パターンで無視対象から外れるファイル
	writeTestFile(t, root, "src/keep.log", "keep")

	// 中身が全て無視された未追跡ディレクトリ
	writeTestFile(t, root, "logs/only.log", "only")
	writeTestFile(t, root, "logs/sub/b.log", "b")

	writeTestFile(t, root, ".env", "API_KEY=12345")
	writeTestFile(t, root, "src/app.log", "log")
	writeTestFile(t, root, "node_modules/pkg/index.js", "js")
	writeTestFile(t, root, "build/out.txt", "out")
	writeTestFile(t, root, "build/日本語.txt", "non-ascii")
	writeTestFile(t, root, "build/node_modules/dep/x.js", "nested")

	// 独自の.gitignoreを持つディレクトリ
	writeTestFile(t, root, "cache/.gitignore", "*\n")
	writeTestFile(t, root, "cache/data/a.bin", "bin")

	// 無視ディレクトリ内の入れ子リポジトリ
	writeTestFile(t, root, "build/nested-repo/file.txt", "nested repo")
	if err := exec.Command("git", "-C", filepath.Join(root, "build/nested-repo"), "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("out.txt", filepath.Join(root, "build/link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("node_modules", filepath.Join(root, "build/linkdir")); err != nil {
		t.Fatal(err)
	}

	return root
}

// legacyIgnoredFiles lists ignored files the way zgt did before --directory.
func legacyIgnoredFiles(t *testing.T, root string) []string {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	var files []string
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" {
			continue
		}
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil || info.IsDir() {
			continue
		}
		files = append(files, rel)
	}
	slices.Sort(files)
	return files
}

func TestGetIgnoredFilesPruned(t *testing.T) {
	root := setupIgnoredRepo(t)

	t.Run("matches per-file listing without duplicates", func(t *testing.T) {
		got, err := getIgnoredFilesPruned(root, nil)
		if err != nil {
			t.Fatalf("getIgnoredFilesPruned failed: %v", err)
		}
		slices.Sort(got)

		want := []string{
			".env",
			"build/link.txt",
			"build/node_modules/dep/x.js",
			"build/out.txt",
			"build/日本語.txt",
			"cache/.gitignore",
			"cache/data/a.bin",
			"dist/untracked.txt",
			"logs/only.log",
			"logs/sub/b.log",
			"node_modules/pkg/index.js",
			"src/app.log",
		}
		if !slices.Equal(got, want) {
			t.Errorf("unexpected files.\n got: %v\nwant: %v", got, want)
		}
		if legacy := legacyIgnoredFiles(t, root); !slices.Equal(got, legacy) {
			t.Errorf("differs from per-file listing.\n   got: %v\nlegacy: %v", got, legacy)
		}
	})

	t.Run("prunes directories matching patterns at any depth", func(t *testing.T) {
		got, err := getIgnoredFilesPruned(root, []string{"node_modules"})
		if err != nil {
			t.Fatalf("getIgnoredFilesPruned failed: %v", err)
		}
		slices.Sort(got)

		want := []string{
			".env",
			"build/link.txt",
			"build/out.txt",
			"build/日本語.txt",
			"cache/.gitignore",
			"cache/data/a.bin",
			"dist/untracked.txt",
			"logs/only.log",
			"logs/sub/b.log",
			"src/app.log",
		}
		if !slices.Equal(got, want) {
			t.Errorf("unexpected files.\n got: %v\nwant: %v", got, want)
		}
	})

	t.Run("does not prune by patterns containing a separator", func(t *testing.T) {
		// パス区切りを含むパターンはファイル単位の判定に任せる
		got, err := getIgnoredFilesPruned(root, []string{"build/node_modules"})
		if err != nil {
			t.Fatalf("getIgnoredFilesPruned failed: %v", err)
		}
		if !slices.Contains(got, "build/node_modules/dep/x.js") {
			t.Errorf("build/node_modules/dep/x.js should be listed, got %v", got)
		}
	})
}

func TestGetIgnoredFilesFromSubdirectory(t *testing.T) {
	root := setupIgnoredRepo(t)

	// zgt sync はサブディレクトリ起点でも呼ばれる
	for sub, want := range map[string][]string{
		"node_modules/pkg": {"index.js"},
		"logs":             {"only.log", "sub/b.log"},
		"cache":            {".gitignore", "data/a.bin"},
	} {
		got, err := GetIgnoredFiles(filepath.Join(root, sub))
		if err != nil {
			t.Errorf("GetIgnoredFiles(%s) failed: %v", sub, err)
			continue
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("GetIgnoredFiles(%s) = %v, want %v", sub, got, want)
		}
	}
}

func TestCopyIgnoredFilesFromIgnoredDirs(t *testing.T) {
	root := setupIgnoredRepo(t)
	dst := t.TempDir()

	if err := CopyIgnoredFiles(root, dst, []string{"node_modules"}, false); err != nil {
		t.Fatalf("CopyIgnoredFiles failed: %v", err)
	}

	for rel, want := range map[string]string{
		".env":             "API_KEY=12345",
		"build/out.txt":    "out",
		"build/日本語.txt":    "non-ascii",
		"build/link.txt":   "out",
		"cache/data/a.bin": "bin",
		"src/app.log":      "log",
	} {
		got, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil {
			t.Errorf("%s should have been copied: %v", rel, err)
			continue
		}
		if string(got) != want {
			t.Errorf("%s content mismatch. got %q, want %q", rel, got, want)
		}
	}

	// シンボリックリンクは実体としてコピー
	if info, err := os.Lstat(filepath.Join(dst, "build/link.txt")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("build/link.txt should be copied as a regular file (info: %v, err: %v)", info, err)
	}

	for _, rel := range []string{
		"node_modules",
		"build/node_modules",
		"build/nested-repo",
		"build/linkdir",
		"dist/tracked.txt",
		"src/keep.log",
	} {
		if _, err := os.Lstat(filepath.Join(dst, rel)); err == nil {
			t.Errorf("%s should NOT have been copied", rel)
		}
	}
}

func TestCopyFile(t *testing.T) {
	t.Run("creates an independent copy with the same mode", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.sh")
		dst := filepath.Join(dir, "dst.sh")
		if err := os.WriteFile(src, []byte("original"), 0755); err != nil {
			t.Fatal(err)
		}

		if err := copyFile(src, dst); err != nil {
			t.Fatalf("copyFile failed: %v", err)
		}

		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0755 {
			t.Errorf("mode mismatch. got %v, want 0755", info.Mode().Perm())
		}

		// コピー先の変更がコピー元へ波及しないこと
		if err := os.WriteFile(dst, []byte("changed"), 0755); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "original" {
			t.Errorf("source was modified through the copy: %q", got)
		}
	})

	t.Run("overwrites an existing destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		dst := filepath.Join(dir, "dst.txt")
		if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte("old content"), 0644); err != nil {
			t.Fatal(err)
		}

		if err := copyFile(src, dst); err != nil {
			t.Fatalf("copyFile failed: %v", err)
		}

		got, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "new" {
			t.Errorf("content mismatch. got %q, want %q", got, "new")
		}
		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Errorf("mode mismatch. got %v, want 0600", info.Mode().Perm())
		}
	})

	t.Run("does not keep the source modification time", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		dst := filepath.Join(dir, "dst.txt")
		if err := os.WriteFile(src, []byte("content"), 0644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(src, old, old); err != nil {
			t.Fatal(err)
		}

		if err := copyFile(src, dst); err != nil {
			t.Fatalf("copyFile failed: %v", err)
		}

		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(info.ModTime()) > time.Hour {
			t.Errorf("destination mtime should be the copy time, got %v", info.ModTime())
		}
	})

	t.Run("does not copy a directory tree", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, "srcdir/a.txt", "a")
		link := filepath.Join(dir, "link")
		if err := os.Symlink("srcdir", link); err != nil {
			t.Fatal(err)
		}

		for _, src := range []string{filepath.Join(dir, "srcdir"), link} {
			dst := filepath.Join(dir, "dst-"+filepath.Base(src))
			if err := copyFile(src, dst); err == nil {
				t.Errorf("copyFile(%s) should fail for a directory", src)
			}
			if info, err := os.Stat(dst); err == nil && info.IsDir() {
				t.Errorf("copyFile(%s) should not create a directory at the destination", src)
			}
		}
	})
}
