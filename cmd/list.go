package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/mocyuto/zgt/internal/config"
	"github.com/mocyuto/zgt/internal/git"
	"github.com/mocyuto/zgt/internal/state"
	"github.com/spf13/cobra"
)

var listShowPath bool

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List all worktrees with PR status",
	RunE: func(cmd *cobra.Command, args []string) error {
		return ListWorktrees(listShowPath)
	},
}

func init() {
	listCmd.Flags().BoolVarP(&listShowPath, "path", "p", false, "show the worktree path column")
	rootCmd.AddCommand(listCmd)
}

// 表示用worktree名（メイン: (main)、zgt add作成: 指定名、その他: ディレクトリ名）
func worktreeName(path string, isMain bool) string {
	if isMain {
		return "(main)"
	}
	if name := state.OriginalBranch(path); name != "" {
		return name
	}
	return filepath.Base(path)
}

// ブランチ名→PR情報（同一ブランチは番号最大のPR）
func fetchPRMap() map[string]git.PRInfo {
	prMap := make(map[string]git.PRInfo)
	if !git.HasGh() {
		return prMap
	}
	prs, err := git.GetPRs()
	if err != nil {
		return prMap
	}
	for _, pr := range prs {
		if existing, ok := prMap[pr.HeadRefName]; !ok || pr.Number > existing.Number {
			prMap[pr.HeadRefName] = pr
		}
	}
	return prMap
}

func ListWorktrees(showPath bool) error {
	wts, err := git.GetWorktrees()
	if err != nil {
		return err
	}

	// PR取得（ネットワーク）とgit statusを並行実行
	prCh := make(chan map[string]git.PRInfo, 1)
	go func() { prCh <- fetchPRMap() }()

	paths := make([]string, len(wts))
	for i, wt := range wts {
		paths[i] = wt.Path
	}
	dirty := git.CheckLocalChangesAll(paths)
	prMap := <-prCh

	_ = state.LoadState()
	portsMap := make(map[string]map[string]int)
	profileMap := make(map[string]string)
	// We don't have a direct way to get all ports by path easily from State
	// Let's just use GetCurrentWorktreePorts logic if we were in that dir,
	// but since we iterate all worktrees, let's just pre-process AppState.
	for _, proj := range state.AppState.Projects {
		for p, wt := range proj.Worktrees {
			portsMap[p] = wt.Ports
			if wt.Profile != "" {
				profileMap[p] = wt.Profile
			}
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	header := "NAME\tCOMMIT\tBRANCH\tSTATUS\tPORTS\tPROFILE"
	if showPath {
		header += "\tPATH"
	}
	fmt.Fprintln(w, header)

	for i, wt := range wts {
		wt.HasLocalChanges = dirty[i]

		head := wt.HEAD
		if len(head) > 7 {
			head = head[:7]
		}

		branchName := ""
		if wt.Branch != "" {
			branchName = strings.TrimPrefix(wt.Branch, "refs/heads/")
			if pr, ok := prMap[branchName]; ok {
				status := strings.ToUpper(pr.State)
				if pr.IsDraft {
					status = "DRAFT"
				}
				branchName += fmt.Sprintf(" (PR:#%d [%s])", pr.Number, status)
			}
		}

		portStr := "-"
		// git may report a symlink-unevaluated path (e.g. /tmp on macOS),
		// while state stores NormalizePath-evaluated paths (/private/tmp).
		// Look up under the normalized path so PORTS / PROFILE line up.
		normPath := state.NormalizePath(wt.Path)
		if ports, ok := portsMap[normPath]; ok {
			var portInfos []string
			for name, idx := range ports {
				basePort := config.AppConfig.Ports[name]
				portInfos = append(portInfos, fmt.Sprintf("%s:%d", name, basePort+idx))
			}
			if len(portInfos) > 0 {
				sort.Strings(portInfos)
				portStr = strings.Join(portInfos, ",")
			}
		}

		statusStr := ""
		if wt.HasLocalChanges {
			statusStr = "[DIRTY]"
		}

		profileStr := "-"
		if p, ok := profileMap[normPath]; ok {
			profileStr = p
		}

		// porcelain出力の先頭がメインworktree
		line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s", worktreeName(wt.Path, i == 0), head, branchName, statusStr, portStr, profileStr)
		if showPath {
			line += "\t" + wt.Path
		}
		fmt.Fprintln(w, line)
	}
	w.Flush()

	return nil
}
