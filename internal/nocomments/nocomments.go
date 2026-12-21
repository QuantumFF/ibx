package nocomments

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	directive     = regexp.MustCompile(`^//(?:[a-z0-9]+:[a-z0-9]|line |extern |export |nolint\b)`)
	hashDirective = regexp.MustCompile(`^#(?:!|\s*shellcheck\s|\s*yaml-language-server:)`)
	heredoc       = regexp.MustCompile(`^<<-?[ \t]*['"]?([A-Za-z_]\w*)['"]?`)
	shellShebang  = regexp.MustCompile(`^#!\s*(?:\S*/)?(?:env\s+(?:-\S+\s+)*)?(?:ba|da|k|z)?sh\b`)
	hashSuffixes  = []string{".sh", ".bash", ".yml", ".yaml", ".toml"}
)

type Comment struct {
	Pos  token.Position
	Text string
}

func Find(fset *token.FileSet, filename string, src []byte) ([]Comment, error) {
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}
	preambles := cgoPreambles(file)
	var found []Comment
	for _, group := range file.Comments {
		if preambles[group] {
			continue
		}
		for _, c := range group.List {
			if !directive.MatchString(c.Text) {
				text, _, _ := strings.Cut(c.Text, "\n")
				found = append(found, Comment{Pos: fset.Position(c.Slash), Text: text})
				break
			}
		}
	}
	return found, nil
}

func FindHash(filename string, src []byte) []Comment {
	s := string(src)
	var found []Comment
	var pending []string
	line, lineStart, groupLine := 1, 0, 0
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; {
		case ch == '\n':
			line, lineStart = line+1, i+1
			for _, terminator := range pending {
				for lineStart < len(s) {
					end := lineEnd(s, lineStart)
					body := s[lineStart:end]
					line, lineStart = line+1, end+1
					if strings.TrimSpace(body) == terminator {
						break
					}
				}
			}
			pending = nil
			i = lineStart - 1
		case ch == '<' && strings.HasPrefix(s[i:], "<<") && !strings.HasPrefix(s[i:], "<<<"):
			if m := heredoc.FindStringSubmatch(s[i:]); m != nil {
				pending = append(pending, m[1])
				i += len(m[0]) - 1
			} else {
				i++
			}
		case ch == '\'' || ch == '"':
			j := i + 1
			for j < len(s) && s[j] != ch && s[j] != '\n' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(s) && s[j] == '\n' {
				j--
			}
			i = j
		case ch == '#' && (i == lineStart || isSpace(s[i-1])):
			end := lineEnd(s, i)
			text := s[i:end]
			alone := strings.TrimSpace(s[lineStart:i]) == ""
			switch {
			case hashDirective.MatchString(text):
				groupLine = 0
			case alone && groupLine > 0 && groupLine == line-1:
				groupLine = line
			default:
				found = append(found, Comment{
					Pos:  token.Position{Filename: filename, Line: line, Column: i - lineStart + 1},
					Text: text,
				})
				groupLine = 0
				if alone {
					groupLine = line
				}
			}
			i = end - 1
		}
	}
	return found
}

func lineEnd(s string, from int) int {
	if end := strings.IndexByte(s[from:], '\n'); end >= 0 {
		return from + end
	}
	return len(s)
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r'
}

func hashFile(path, name string) (bool, error) {
	ext := filepath.Ext(name)
	if slices.Contains(hashSuffixes, ext) {
		return true, nil
	}
	if ext != "" {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 128)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, err
	}
	return shellShebang.Match(head[:n]), nil
}

func cgoPreambles(file *ast.File) map[*ast.CommentGroup]bool {
	preambles := map[*ast.CommentGroup]bool{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}
		for _, spec := range gen.Specs {
			if imp := spec.(*ast.ImportSpec); imp.Path.Value == `"C"` {
				preambles[gen.Doc] = true
				preambles[imp.Doc] = true
			}
		}
	}
	return preambles
}

func Repository(root string) ([]Comment, error) {
	fset := token.NewFileSet()
	var found []Comment
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && ignoredDir(path, name) {
				return filepath.SkipDir
			}
			return nil
		}
		goFile := strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
		slashedFile := slices.Contains(slashedSuffixes, filepath.Ext(name))
		hash := false
		if !goFile && !slashedFile {
			if hash, err = hashFile(path, name); err != nil || !hash {
				return err
			}
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if hash {
			found = append(found, FindHash(rel, src)...)
			return nil
		}
		if slashedFile {
			found = append(found, FindSlashed(rel, src)...)
			return nil
		}
		comments, err := Find(fset, rel, src)
		if err != nil {
			return err
		}
		found = append(found, comments...)
		return nil
	})
	return found, err
}

func ignoredDir(path, name string) bool {
	if name == "testdata" || name == "vendor" || name == "node_modules" || name == "dist" || (strings.HasPrefix(name, ".") && name != ".github") || strings.HasPrefix(name, "_") {
		return true
	}
	for _, own := range []string{"go.mod", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(path, own)); err == nil {
			return true
		}
	}
	return false
}
