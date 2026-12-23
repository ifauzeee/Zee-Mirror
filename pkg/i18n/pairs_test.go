package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	verb     = regexp.MustCompile(`%[-+0-9.]*[a-zA-Z%]`)
	code     = regexp.MustCompile("(?s)```.*?```|`[^`]*`")
	escaped  = regexp.MustCompile(`\\[_*\[\]()~>#+=|{}.!-]`)
	reserved = regexp.MustCompile(`[\[\]()~>#+=|{}.!-]`)
)

// literal returns the value of a string literal or of several joined by +.
func literal(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(e.Value)
		return s, err == nil && e.Kind == token.STRING
	case *ast.BinaryExpr:
		x, okX := literal(e.X)
		y, okY := literal(e.Y)
		return x + y, okX && okY && e.Op == token.ADD
	}
	return "", false
}

func checkPair(t *testing.T, where, id, en string) {
	t.Helper()
	if id == "" || en == "" {
		t.Errorf("%s: empty text: %q / %q", where, id, en)
	}
	if !slices.Equal(verb.FindAllString(id, -1), verb.FindAllString(en, -1)) {
		t.Errorf("%s: different parameters: %q / %q", where, id, en)
	}
	id, en = code.ReplaceAllString(verb.ReplaceAllString(id, ""), ""), code.ReplaceAllString(verb.ReplaceAllString(en, ""), "")
	markdown := escaped.MatchString(id + en)
	for _, text := range []string{id, en} {
		plain := strings.TrimSuffix(escaped.ReplaceAllString(text, ""), "`") // the code part may follow the text
		if markdown && reserved.MatchString(plain) {
			t.Errorf("%s: Telegram rejects this without a backslash: %q", where, text)
		}
		if strings.Count(plain, "*")%2 != 0 || strings.Contains(plain, "`") {
			t.Errorf("%s: formatting that is not closed: %q", where, text)
		}
	}
}

func TestTextPairs(t *testing.T) {
	pairs := 0
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			var texts []ast.Expr
			switch n := n.(type) {
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Pick" && len(n.Args) == 3 {
					texts = n.Args[1:]
				}
			case *ast.CompositeLit:
				if f, ok := n.Type.(*ast.SelectorExpr); ok && f.Sel.Name == "Text" && len(n.Elts) == 2 {
					for _, e := range n.Elts {
						texts = append(texts, e.(*ast.KeyValueExpr).Value)
					}
				}
			}
			if len(texts) != 2 {
				return true
			}
			id, okID := literal(texts[0])
			en, okEN := literal(texts[1])
			if okID && okEN {
				pairs++
				checkPair(t, fset.Position(n.Pos()).String(), id, en)
			}
			return true
		})
		return nil
	})
	if err != nil || pairs < 500 {
		t.Errorf("checked %d pairs, error %v", pairs, err)
	}

	if len(translations) != 2 || len(translations["id"]) != len(translations["en"]) {
		t.Errorf("the tables have %d and %d texts", len(translations["id"]), len(translations["en"]))
	}
	for key, id := range translations["id"] {
		checkPair(t, key, id, translations["en"][key])
	}
}

func TestError(t *testing.T) {
	text := "network error accessing https://a: daily usage limit exceeded, URLs processed: 1/3"
	if got := Error("en", text); got != text {
		t.Error(got)
	}
	want := "gangguan jaringan saat membuka https://a: batas pemakaian terlampaui, URL diproses: 1/3"
	if got := Error("id", text); got != want {
		t.Error(got)
	}
	if Pick("ja", "id", "en") != "id" || Pick("en", "id", "en") != "en" {
		t.Error("everyone who did not choose English gets Indonesian")
	}
}
