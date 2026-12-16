package git

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mocyuto/zgt/internal/config"
)

// copyFile copies a single file from src to dst.
// 新規作成時はCoWクローンを優先、不可なら通常コピー。
func copyFile(src, dst string) error {
	// ディレクトリはクローンでツリーごと複製されるため通常ファイルに限定
	if info, err := os.Stat(src); err == nil && info.Mode().IsRegular() {
		if err := cloneFile(src, dst); err == nil {
			// クローンはmtimeも引き継ぐため通常コピーと同じくコピー時刻へ更新
			now := time.Now()
			return os.Chtimes(dst, now, now)
		}
	}
	return copyFileContents(src, dst)
}

// copyFileContents copies file contents and mode from src to dst.
func copyFileContents(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return err
	}

	sourceInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	return os.Chmod(dst, sourceInfo.Mode())
}

// getIgnoredFilesBase returns the raw list of ignored files from git.
func getIgnoredFilesBase(dir string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "--others", "--ignored", "--exclude-standard")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list ignored files: %v", err)
	}

	var files []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		relPath := scanner.Text()
		if relPath == "" {
			continue
		}

		// Explicitly skip zgt configuration files
		isConfig := false
		for _, cfgName := range config.LocalConfigNames {
			if relPath == cfgName {
				isConfig = true
				break
			}
		}
		if isConfig {
			continue
		}

		// Check if it's a file (not directory)
		src := filepath.Join(dir, relPath)
		info, err := os.Stat(src)
		if err != nil || info.IsDir() {
			continue
		}

		files = append(files, relPath)
	}

	return files, nil
}

// getIgnoredFilesPruned returns the same files as getIgnoredFilesBase for a
// worktree root, without descending into directories whose name matches prunePatterns.
// サブディレクトリ起点ではgitの出力形式が変わるためroot専用。
func getIgnoredFilesPruned(root string, prunePatterns []string) ([]string, error) {
	// --directory: 丸ごと無視されたディレクトリを1エントリで取得
	cmd := exec.Command("git", "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		// ディレクトリ単位の列挙に失敗した場合はファイル単位の列挙
		return getIgnoredFilesBase(root)
	}

	var files []string
	var walkedDirs []string // 処理済みディレクトリ（末尾スラッシュ付き）
	for _, entry := range strings.Split(string(out), "\x00") {
		if entry == "" {
			continue
		}

		// 中身が全て無視された未追跡ディレクトリは配下も別エントリで返るため重複を除外
		if slices.ContainsFunc(walkedDirs, func(d string) bool { return strings.HasPrefix(entry, d) }) {
			continue
		}

		if strings.HasSuffix(entry, "/") {
			files = append(files, walkIgnoredDir(root, strings.TrimSuffix(entry, "/"), prunePatterns)...)
			walkedDirs = append(walkedDirs, entry)
			continue
		}

		// Explicitly skip zgt configuration files
		if slices.Contains(config.LocalConfigNames, entry) {
			continue
		}

		// Check if it's a file (not directory)
		info, err := os.Stat(filepath.Join(root, entry))
		if err != nil || info.IsDir() {
			continue
		}

		files = append(files, entry)
	}

	return files, nil
}

// walkIgnoredDir returns files under an ignored directory, relative to root.
// relDir はgitが返すスラッシュ区切りの相対パス。
func walkIgnoredDir(root, relDir string, prunePatterns []string) []string {
	if hasIgnoredPathPart(relDir, prunePatterns) {
		return nil
	}

	var files []string
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(relDir)), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// 読めないエントリは対象外
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			if matchesAnyPattern(d.Name(), prunePatterns) {
				return filepath.SkipDir
			}
			// 入れ子のgitリポジトリは対象外
			if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() {
			// シンボリックリンクはリンク先が通常ファイルのときのみ対象
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		// gitの出力と同じスラッシュ区切り
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files
}

// matchesAnyPattern checks if a single path element matches any pattern.
func matchesAnyPattern(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if match, err := filepath.Match(pattern, name); err == nil && match {
			return true
		}
	}
	return false
}

// hasIgnoredPathPart checks if any element of a slash-separated path matches any pattern.
func hasIgnoredPathPart(relPath string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	return slices.ContainsFunc(strings.Split(relPath, "/"), func(part string) bool {
		return matchesAnyPattern(part, patterns)
	})
}

// isPathIgnoredByPatterns checks if a path matches any of the given ignore patterns.
func isPathIgnoredByPatterns(relPath string, ignorePatterns []string) bool {
	for _, pattern := range ignorePatterns {
		// Check if pattern matches the full path
		match, err := filepath.Match(pattern, relPath)
		if err == nil && match {
			return true
		}

		// Check if pattern matches any part of the path
		pathParts := strings.Split(relPath, string(os.PathSeparator))
		for i := range pathParts {
			match, err := filepath.Match(pattern, pathParts[i])
			if err == nil && match {
				return true
			}

			subPath := strings.Join(pathParts[i:], string(os.PathSeparator))
			match, err = filepath.Match(pattern, subPath)
			if err == nil && match {
				return true
			}
		}
	}
	return false
}
