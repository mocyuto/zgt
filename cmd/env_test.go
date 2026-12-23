package cmd

import (
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/mocyuto/zgt/internal/config"
	"github.com/mocyuto/zgt/internal/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvCmd_ShellSafe(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home) // 実stateの読み込み防止
	t.Chdir(t.TempDir())
	branch := "f$(echo${IFS}PWN)"
	for _, args := range [][]string{
		{"init", "-q", "-b", branch},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		out, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, string(out))
	}

	origConfig, origState := config.AppConfig, state.AppState
	defer func() { config.AppConfig, state.AppState = origConfig, origState }()
	config.AppConfig = config.Config{
		Ports: map[string]int{"api": 3000},
		Env: map[string]string{
			"ZGT_T_BRANCH": "{{.Branch}}",
			"ZGT_T_HOME":   "$HOME/`echo x`/{{.Branch}}",
			"ZGT_T_QUOTE":  "it's",
		},
	}

	r, w, err := os.Pipe()
	require.NoError(t, err)
	origStdout := os.Stdout
	os.Stdout = w
	runErr := envCmd.RunE(envCmd, nil)
	os.Stdout = origStdout
	w.Close()
	script, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, runErr)

	// 設定の変数だけの展開と、プレースホルダー値の維持の確認
	out, err := exec.Command("/bin/sh", "-c",
		`eval "$1"; printf '%s\n' "$ZGT_T_BRANCH" "$ZGT_T_HOME" "$ZGT_T_QUOTE"`, "sh", string(script)).Output()
	require.NoError(t, err)
	assert.Equal(t, branch+"\n"+home+"/x/"+branch+"\nit's\n", string(out))
}
