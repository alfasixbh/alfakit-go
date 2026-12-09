package alfakit

import (
	"bytes"
	stdhtml "html"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// markdownRenderer renders GitHub-flavoured Markdown (Laravel's Str::markdown) with raw HTML
// escaped as text (`html_input: escape`).
var markdownRenderer = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(escapedHTML{}, 0))),
)

// MarkdownToHTML renders Markdown as sanitised HTML (PHP: Html::markdown).
func MarkdownToHTML(markdown string) string {
	var out bytes.Buffer
	if err := markdownRenderer.Convert([]byte(markdown), &out); err != nil {
		return ""
	}
	return SanitizeHTML(out.String())
}

// escapedHTML renders raw HTML in Markdown as text.
type escapedHTML struct{}

// RegisterFuncs renders HTML blocks and inline HTML escaped.
func (escapedHTML) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindHTMLBlock, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		block := node.(*ast.HTMLBlock)
		if entering {
			lines := block.Lines()
			for i := 0; i < lines.Len(); i++ {
				segment := lines.At(i)
				_, _ = w.WriteString(stdhtml.EscapeString(string(segment.Value(source))))
			}
		} else if block.HasClosure() {
			_, _ = w.WriteString(stdhtml.EscapeString(string(block.ClosureLine.Value(source))))
		}
		return ast.WalkContinue, nil
	})
	r.Register(ast.KindRawHTML, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			segments := node.(*ast.RawHTML).Segments
			for i := 0; i < segments.Len(); i++ {
				segment := segments.At(i)
				_, _ = w.WriteString(stdhtml.EscapeString(string(segment.Value(source))))
			}
		}
		return ast.WalkSkipChildren, nil
	})
}
