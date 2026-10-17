package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

const hint = "comment inside function body: make the code self-explanatory (rename, extract a function, name a constant) or move the contract to the doc comment"

var allowedPrefixes = []string{"//nolint:", "//go:", "//lint:"}

var todoWithTask = regexp.MustCompile(`^// TODO\(R\d+(\.\d+)*\): \S`)

var aaaMarkers = []string{"// Arrange", "// Act", "// Assert"}

type Finding struct {
	File string
	Line int
	Text string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: %s\n\t%s", f.File, f.Line, hint, f.Text)
}

func IsChecked(filename string) bool {
	return strings.HasSuffix(filename, ".go") && !strings.HasSuffix(filename, "_test.go")
}

func Check(filename string, src []byte) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}

	bodies := functionBodies(file)
	allowed := allowedCommentsIn(file.Name.Name)
	var findings []Finding
	for _, group := range file.Comments {
		for _, c := range group.List {
			if allowed(c.Text) || !insideAny(c.Pos(), bodies) {
				continue
			}
			findings = append(findings, Finding{
				File: filename,
				Line: fset.Position(c.Pos()).Line,
				Text: c.Text,
			})
		}
	}
	slices.SortFunc(findings, func(a, b Finding) int { return a.Line - b.Line })
	return findings, nil
}

func functionBodies(file *ast.File) []*ast.BlockStmt {
	var bodies []*ast.BlockStmt
	ast.Inspect(file, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			if fn.Body != nil {
				bodies = append(bodies, fn.Body)
			}
		case *ast.FuncLit:
			bodies = append(bodies, fn.Body)
		}
		return true
	})
	return bodies
}

func insideAny(pos token.Pos, bodies []*ast.BlockStmt) bool {
	return slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool {
		return b.Lbrace < pos && pos < b.Rbrace
	})
}

func allowedCommentsIn(pkg string) func(string) bool {
	var markers []string
	if strings.HasSuffix(pkg, "test") {
		markers = aaaMarkers
	}
	return func(text string) bool {
		return slices.Contains(markers, text) || isAllowed(text)
	}
}

func isAllowed(text string) bool {
	if todoWithTask.MatchString(text) {
		return true
	}
	return slices.ContainsFunc(allowedPrefixes, func(prefix string) bool {
		return strings.HasPrefix(text, prefix)
	})
}
