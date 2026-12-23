package template

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"text/template/parse"
)

const valueFunc = "_zgt_value"

// ExportStatement returns a shell statement exporting tmpl as key.
// Shell syntax written in tmpl itself ($HOME, $(...)) is left for the shell to
// expand, while template action output is always passed literally.
func ExportStatement(key, tmpl string, ctx Context) string {
	literals, values, err := splitTemplate(tmpl, ctx)
	if err != nil {
		// Replaceと同じく元の文字列へのフォールバック
		literals, values = []string{tmpl}, nil
	}

	var assigns, body strings.Builder
	var vars []string
	seen := "" // ここまでの設定由来の文字列
	for i, lit := range literals {
		seen += lit
		quoted := strconv.Quote(lit)
		quoted = quoted[1 : len(quoted)-1]
		if i == len(values) {
			body.WriteString(quoted)
			break
		}

		if !strings.ContainsAny(seen, "$`") {
			body.WriteString(quoted + quoteInDouble(values[i]))
			continue
		}

		// コマンド置換内や変数名の直後でも値を構文として解釈させないための変数経由
		name := fmt.Sprintf("_zgt_%d", len(vars))
		vars = append(vars, name)
		fmt.Fprintf(&assigns, "%s=%s; ", name, ShellQuote(values[i]))
		ref := "${" + name + "}"
		quotedBy, backtick := scanSubstitution(seen)
		if quotedBy == '\'' {
			ref = `'"` + ref + `"'`
		} else if n := len(lit) - len(strings.TrimRight(lit, "$")); n%2 == 1 {
			// 直前の $ と参照の結合防止
			escaped := `\$`
			if backtick {
				escaped = `\\\$` // バッククォートで1段外れる分の追加
			}
			quoted = quoted[:len(quoted)-1] + escaped
		}
		body.WriteString(quoted + ref)
	}

	stmt := fmt.Sprintf(`%sexport %s="%s"`, assigns.String(), key, body.String())
	if len(vars) > 0 {
		stmt += "; unset " + strings.Join(vars, " ")
	}
	return stmt
}

var plainValue = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]*$`)

// quoteInDouble は二重引用符内に置く値のクォート
// SJISなどで \ が前のバイトと結合するため、バックスラッシュではなく単一引用符を使用（EUC-JPは未対策）
func quoteInDouble(s string) string {
	if plainValue.MatchString(s) {
		return s
	}
	return `"` + ShellQuote(s) + `"`
}

// scanSubstitution reports the quote character (0 if none) and whether a
// backtick substitution is open at the end of s, within command substitutions.
// Only affects how a value reference is written, not safety.
func scanSubstitution(s string) (quotedBy byte, backtick bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		// $() 内の " は \" として出力されるため、引用符になるのはバッククォート内のみ
		isQuote := c == '\'' && (depth > 0 || backtick) || c == '"' && backtick
		switch {
		case quotedBy != 0:
			if c == quotedBy {
				quotedBy = 0
			}
		case isQuote:
			quotedBy = c
		case c == '`':
			backtick = !backtick
		case c == '(' && (depth > 0 || i > 0 && s[i-1] == '$'):
			depth++
		case c == ')' && depth > 0:
			depth--
		}
	}
	return quotedBy, backtick
}

// splitTemplate executes tmpl and separates its literal text from the action
// output. values[i] sits between literals[i] and literals[i+1].
func splitTemplate(tmpl string, ctx Context) (literals, values []string, err error) {
	const mark = "\x00"
	t, err := template.New("zgt").Funcs(funcMap).Funcs(template.FuncMap{
		valueFunc: func(v any) string {
			values = append(values, fmt.Sprint(v))
			return mark
		},
	}).Parse(strings.ReplaceAll(tmpl, mark, ""))
	if err != nil {
		return nil, nil, err
	}
	for _, tt := range t.Templates() {
		markActions(tt.Root)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return nil, nil, err
	}
	return strings.Split(buf.String(), mark), values, nil
}

// markActions は出力を持つ全アクションの末尾への valueFunc 追加
func markActions(list *parse.ListNode) {
	if list == nil {
		return
	}
	for _, n := range list.Nodes {
		switch n := n.(type) {
		case *parse.ActionNode:
			if len(n.Pipe.Decl) == 0 {
				n.Pipe.Cmds = append(n.Pipe.Cmds, &parse.CommandNode{
					NodeType: parse.NodeCommand,
					Args:     []parse.Node{parse.NewIdentifier(valueFunc).SetPos(n.Pos)},
				})
			}
		case *parse.IfNode:
			markActions(n.List)
			markActions(n.ElseList)
		case *parse.RangeNode:
			markActions(n.List)
			markActions(n.ElseList)
		case *parse.WithNode:
			markActions(n.List)
			markActions(n.ElseList)
		}
	}
}
