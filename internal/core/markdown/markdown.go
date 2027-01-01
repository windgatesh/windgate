package markdown

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type Kind uint8

const (
	Paragraph Kind = iota
	Heading
	Code
	Table
	Rule
)

const (
	bullet   = "•"
	maxDepth = 8
)

var webSchemes = map[string]struct{}{"http": {}, "https": {}}

type Span struct {
	Text   string
	Link   string
	Bold   bool
	Italic bool
	Code   bool
}

type Block struct {
	Kind   Kind
	Level  int
	Depth  int
	Marker string
	Quote  bool
	Tight  bool
	Text   string
	Spans  []Span
	Rows   [][][]Span
}

type reader struct {
	source []byte
	blocks []Block
	marker string
}

type place struct {
	level int
	depth int
	quote bool
	tight bool
}

func Parse(source string) []Block {
	reading := reader{source: []byte(source)}
	parser := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Linkify)).Parser()
	reading.children(parser.Parse(text.NewReader(reading.source)), place{})
	return reading.blocks
}

func (reading *reader) children(parent ast.Node, at place) {
	at.level++

	if at.level > maxDepth {
		return
	}

	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		reading.block(node, at)
	}
}

func (reading *reader) block(node ast.Node, at place) {
	switch node := node.(type) {
	case *ast.Heading:
		reading.add(Block{Kind: Heading, Level: node.Level, Spans: reading.spans(node)}, at)
	case *ast.Paragraph, *ast.TextBlock:
		if spans := reading.spans(node); len(spans) > 0 {
			reading.add(Block{Spans: spans}, at)
		}
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		reading.add(Block{Kind: Code, Text: strings.TrimRight(string(node.Lines().Value(reading.source)), "\n")}, at)
	case *ast.ThematicBreak:
		reading.add(Block{Kind: Rule}, at)
	case *ast.Blockquote:
		at.quote = true
		reading.children(node, at)
	case *ast.List:
		reading.list(node, at)
	case *extast.Table:
		reading.add(Block{Kind: Table, Rows: reading.rows(node)}, at)
	}
}

func (reading *reader) add(block Block, at place) {
	block.Depth, block.Quote, block.Tight = at.depth, at.quote, at.tight
	block.Marker, reading.marker = reading.marker, ""
	reading.blocks = append(reading.blocks, block)
}

func (reading *reader) list(list *ast.List, at place) {
	at.depth++
	at.tight = list.IsTight
	number := list.Start

	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		reading.marker = bullet

		if list.IsOrdered() {
			reading.marker = strconv.Itoa(number) + "."
			number++
		}

		reading.children(item, at)
		reading.marker = ""
	}
}

func (reading *reader) rows(table *extast.Table) [][][]Span {
	var rows [][][]Span

	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		var cells [][]Span

		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, reading.spans(cell))
		}

		rows = append(rows, cells)
	}

	return rows
}

func (reading *reader) spans(parent ast.Node) []Span {
	var spans []Span
	reading.inline(parent, Span{}, 0, &spans)
	return spans
}

func (reading *reader) inline(parent ast.Node, style Span, level int, spans *[]Span) {
	if level > maxDepth {
		return
	}

	write := func(style Span, text string) {
		style.Text = text
		last := len(*spans) - 1

		if last >= 0 && (*spans)[last].sameStyle(style) {
			(*spans)[last].Text += text
			return
		}

		if text != "" {
			*spans = append(*spans, style)
		}
	}

	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		inner := style

		switch node := node.(type) {
		case *ast.Text:
			write(style, reading.text(node, style.Code))
		case *ast.String:
			write(style, string(node.Value))
		case *ast.AutoLink:
			inner.Link = webLink(string(node.URL(reading.source)))
			write(inner, string(node.Label(reading.source)))
		case *ast.Emphasis:
			inner.Bold = inner.Bold || node.Level > 1
			inner.Italic = inner.Italic || node.Level == 1
			reading.inline(node, inner, level+1, spans)
		case *ast.CodeSpan:
			inner.Code = true
			reading.inline(node, inner, level+1, spans)
		case *ast.Link:
			inner.Link = webLink(string(node.Destination))
			reading.inline(node, inner, level+1, spans)
		case *ast.Image:
			reading.inline(node, inner, level+1, spans)
		}
	}
}

func (reading *reader) text(node *ast.Text, raw bool) string {
	value := node.Value(reading.source)

	if raw {
		return strings.ReplaceAll(string(value), "\n", " ")
	}

	shown := string(util.UnescapePunctuations(util.ResolveEntityNames(util.ResolveNumericReferences(value))))

	switch {
	case node.HardLineBreak():
		return shown + "\n"
	case node.SoftLineBreak():
		return shown + " "
	}

	return shown
}

func (span Span) sameStyle(other Span) bool {
	span.Text = other.Text
	return span == other
}

func webLink(link string) string {
	parsed, err := url.Parse(link)

	if err != nil || parsed.Host == "" {
		return ""
	}

	if _, ok := webSchemes[strings.ToLower(parsed.Scheme)]; !ok {
		return ""
	}

	return link
}

func Plain(spans []Span) string {
	var out strings.Builder

	for _, span := range spans {
		out.WriteString(span.Text)
	}

	return out.String()
}
