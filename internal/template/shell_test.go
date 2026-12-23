package template

import (
	"os/exec"
	"strings"
	"testing"
)

func TestExportStatement(t *testing.T) {
	const evil = "f$(echo${IFS}PWN)`echo${IFS}PWN`;echo${IFS}PWN;\"\\'é"
	const host = "f$(echo${IFS}PWN)`echo${IFS}PWN`;echo${IFS}PWN;\"\\'é-x"
	const dq = `"`

	tests := []struct {
		name, tmpl, branch, want string
	}{
		{"plain", "{{.Repo}}-{{.Branch}}", "feat/a", "repo-feat/a"},
		{"config variable", "$HOME/bin:${HOME}", "", "/h/bin:/h"},
		{"config command", "$(echo ok)`echo ok`", "", "okok"},
		{"config quotes and backslash", `it's "a" \n`, "", `it's "a" \n`},
		{"config newline same as before", "a\nb", "", `a\nb`},
		{"value only", "{{.Branch}}", evil, evil},
		{"value before variable", "{{.Branch}}$HOME", evil, evil + "/h"},
		{"value after variable", "$HOME/{{.Branch}}/{{.Branch}}", evil, "/h/" + evil + "/" + evil},
		{"value joined to variable name", "$HOME{{.Branch}}", "X", "/hX"},
		{"value after dollar", "${{.Branch}}", "(echo${IFS}PWN)", "$(echo${IFS}PWN)"},
		{"value after dollar name", "${{.Branch}}", "HOME", "$HOME"},
		{"value in braces default", "${ZGT_UNSET:-{{.Branch}}}", evil, evil},
		{"value in command", "$(printf %s {{.Branch}})", evil, evil},
		{"value in quoted command arg", "$(printf %s '{{.Branch}}' | tr / -)", evil, evil},
		{"value in backticks", "`printf %s {{.Branch}}`", evil, evil},
		{"value in quoted backticks arg", "`printf %s '{{.Branch}}'`", evil, evil},
		{"value after dollar in backticks", "`echo ${{.Branch}}`", "main", "$main"},
		{"apostrophe in double quotes in backticks", "`echo \"it's {{.Branch}}\"`", "main", "it's main"},
		{"range with break", `$HOME{{range 3}}{{.}}{{$.Branch}}{{break}}{{end}}`, evil, "/h0" + evil},
		{"value after command and apostrophe", "$(echo 'a') it's {{.Branch}}", evil, "a it's " + evil},
		{"case pattern in command", "$(case a in (a) printf %s {{.Branch}};; esac)", evil, evil},
		{"nested shell with shellquote", "$(sh -c 'printf %s {{.Branch | shellquote}}')", evil, evil},
		{"hostname", "$HOME/{{.Branch | hostname}}", evil + "/x", "/h/" + host},
		{"condition", `{{if eq .Branch "a$b"}}$HOME/{{.Branch}}{{else}}no{{end}}`, "a$b", "/h/a$b"},
		{"condition else", `{{if eq .Branch "main"}}$HOME{{else}}{{.Branch}}{{end}}`, evil, evil},
		{"with and variable", `{{with $b := .Branch}}{{$b}}{{end}}`, evil, evil},
		{"define", `{{define "x"}}{{.Branch}}{{end}}$HOME{{template "x" .}}`, evil, "/h" + evil},
		{"invalid template", "{{.Branch", evil, "{{.Branch"},
		{"unknown field", "{{.Nope}}" + dq, evil, "{{.Nope}}" + dq},
	}
	for _, shell := range []string{"sh", "bash", "zsh", "dash"} {
		bin, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		for _, tt := range tests {
			t.Run(shell+"/"+tt.name, func(t *testing.T) {
				stmt := ExportStatement("V", tt.tmpl, Context{Branch: tt.branch, Repo: "repo"})
				cmd := exec.Command(bin, "-c", `eval "$1"; printf %s "$V"; printf %s "${_zgt_0-}"`, "sh", stmt)
				cmd.Env = []string{"HOME=/h", "PATH=/usr/bin:/bin", "LC_ALL=en_US.UTF-8"}
				out, err := cmd.CombinedOutput()
				if err != nil || string(out) != tt.want {
					t.Errorf("stmt: %s\n got %q (%v)\nwant %q", stmt, out, err, tt.want)
				}
			})
		}
	}
}

// SJISの2バイト文字による \\ の取り込み対策の確認
func TestExportStatement_SJISLocale(t *testing.T) {
	out, err := exec.Command("locale", "-a").Output()
	if err != nil || !strings.Contains(string(out), "ja_JP.SJIS") {
		t.Skip("ja_JP.SJIS locale not available")
	}
	const branch = "あ$(echo${IFS}PWN)"
	for _, tmpl := range []string{"{{.Branch}}", "$HOME{{.Branch}}"} {
		stmt := ExportStatement("V", tmpl, Context{Branch: branch})
		cmd := exec.Command("bash", "-c", `eval "$1"; printf %s "$V"`, "sh", stmt)
		cmd.Env = []string{"HOME=", "PATH=/usr/bin:/bin", "LC_ALL=ja_JP.SJIS"}
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != branch {
			t.Errorf("%s: got %q (%v), want %q", stmt, out, err, branch)
		}
	}
}
