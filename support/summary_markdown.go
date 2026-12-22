package support

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type rawHTMLStripper struct{}

func (rawHTMLStripper) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	var toRemove []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		if n.Kind() == ast.KindHTMLBlock || n.Kind() == ast.KindRawHTML {
			toRemove = append(toRemove, n)
			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	for _, n := range toRemove {
		if parent := n.Parent(); parent != nil {
			parent.RemoveChild(parent, n)
		}
	}
}

var summaryMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(
		parser.WithASTTransformers(
			util.Prioritized(rawHTMLStripper{}, 1000),
		),
	),
)

func RenderSummaryMarkdown(content *string) *string {
	if content == nil {
		return nil
	}

	rendered := RenderSummaryMarkdownString(*content)
	return &rendered
}

func RenderSummaryMarkdownString(content string) string {
	var buf bytes.Buffer
	if err := summaryMarkdown.Convert([]byte(content), &buf); err != nil {
		return ""
	}

	return buf.String()
}
