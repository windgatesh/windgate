package prose

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/x/richtext"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/markdown"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	linkKey     = "link"
	indent      = unit.Dp(20)
	quoteIndent = unit.Dp(14)
	quoteBar    = unit.Dp(2)
	codePadding = unit.Dp(14)
	cellPadding = unit.Dp(8)
	blockGap    = unit.Dp(14)
	tightGap    = unit.Dp(6)
	headingGap  = unit.Dp(14)
	codeLift    = 0.05
	lineScale   = 1.45
)

type Document struct {
	blocks []block
}

type block struct {
	markdown.Block
	texts []richtext.InteractiveText
}

func New(blocks []markdown.Block) *Document {
	document := &Document{}

	for _, parsed := range blocks {
		cells := 1

		for _, row := range parsed.Rows {
			cells += len(row)
		}

		document.blocks = append(document.blocks, block{Block: parsed, texts: make([]richtext.InteractiveText, cells)})
	}

	return document
}

func (document *Document) Len() int {
	return len(document.blocks)
}

func (document *Document) Layout(ui *kit.Kit, gtx Context, index int, open func(link string)) Dimensions {
	shown := &document.blocks[index]
	gap := blockGap

	if shown.Tight && index+1 < len(document.blocks) && document.blocks[index+1].Tight {
		gap = tightGap
	}

	inset := layout.Inset{Bottom: gap, Left: indent * unit.Dp(max(shown.Depth-1, 0))}

	if shown.Kind == markdown.Heading && index > 0 {
		inset.Top = headingGap
	}

	return inset.Layout(gtx, func(gtx Context) Dimensions {
		return shown.quoted(ui, gtx, func(gtx Context) Dimensions { return shown.marked(ui, gtx, open) })
	})
}

func (shown *block) quoted(ui *kit.Kit, gtx Context, content layout.Widget) Dimensions {
	if !shown.Quote {
		return content(gtx)
	}

	dims := layout.Inset{Left: quoteIndent}.Layout(gtx, content)
	kit.Rect(gtx, image.Rect(0, 0, gtx.Dp(quoteBar), dims.Size.Y), ui.Th.Border)
	return dims
}

func (shown *block) marked(ui *kit.Kit, gtx Context, open func(link string)) Dimensions {
	if shown.Depth == 0 {
		return shown.content(ui, gtx, open)
	}

	if shown.Marker != "" {
		marker := []markdown.Span{{Text: shown.Marker}}
		mark := gtx
		mark.Constraints.Min = image.Point{}
		style := shown.styled(ui, nil, marker, ui.Th.TextSize, font.Normal)
		style.Styles[0].Color = ui.Th.TextFaint
		style.Layout(mark)
	}

	return layout.Inset{Left: indent}.Layout(gtx, func(gtx Context) Dimensions { return shown.content(ui, gtx, open) })
}

func (shown *block) content(ui *kit.Kit, gtx Context, open func(link string)) Dimensions {
	th := ui.Th

	switch shown.Kind {
	case markdown.Heading:
		return shown.text(ui, gtx, 0, shown.Spans, headingSize(ui, shown.Level), font.SemiBold, open)
	case markdown.Code:
		return shown.code(ui, gtx)
	case markdown.Rule:
		size := image.Pt(gtx.Constraints.Max.X, 1)
		kit.Rect(gtx, image.Rectangle{Max: size}, th.Divider)
		return Dimensions{Size: size}
	case markdown.Table:
		return shown.table(ui, gtx, open)
	}

	return shown.text(ui, gtx, 0, shown.Spans, th.TextSize, font.Normal, open)
}

func headingSize(ui *kit.Kit, level int) unit.Sp {
	switch level {
	case 1:
		return ui.Th.TextSizeTitle
	case 2:
		return ui.Th.TextSizeLarge
	}

	return ui.Th.TextSize
}

func (shown *block) text(ui *kit.Kit, gtx Context, slot int, spans []markdown.Span, size unit.Sp, weight font.Weight, open func(link string)) Dimensions {
	state := &shown.texts[slot]

	for {
		span, event, ok := state.Update(gtx)

		if !ok {
			break
		}

		if link, isLink := span.Get(linkKey).(string); isLink && event.Type == richtext.Click {
			open(link)
		}
	}

	return shown.styled(ui, state, spans, size, weight).Layout(gtx)
}

func (shown *block) styled(ui *kit.Kit, state *richtext.InteractiveText, spans []markdown.Span, size unit.Sp, weight font.Weight) richtext.TextStyle {
	th := ui.Th
	styles := make([]richtext.SpanStyle, 0, len(spans))

	for _, span := range spans {
		style := richtext.SpanStyle{Font: ui.Font(weight), Size: size, Color: th.TextMuted, Content: span.Text}

		if shown.Kind == markdown.Heading || span.Bold || span.Code {
			style.Color = th.Text
		}

		if span.Bold {
			style.Font.Weight = font.SemiBold
		}

		if span.Italic {
			style.Font.Style = font.Italic
		}

		if span.Code {
			style.Font.Typeface = fonts.Mono
		}

		if span.Link != "" {
			style.Color, style.Interactive = th.Accent, true
			style.Set(linkKey, span.Link)
		}

		styles = append(styles, style)
	}

	text := richtext.Text(state, ui.Shaper, styles...)
	text.LineHeightScale = lineScale
	return text
}

func (shown *block) code(ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(codePadding).Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Mono: true, Size: th.TextSizeSmall, MaxLines: strings.Count(shown.Text, "\n")*8 + 8}, shown.Text)
	})
	call := macro.Stop()
	kit.RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.Radius), th.Raised(codeLift))
	call.Add(gtx.Ops)
	return dims
}

func (shown *block) table(ui *kit.Kit, gtx Context, open func(link string)) Dimensions {
	rows := make([]layout.FlexChild, 0, len(shown.Rows))
	slot := 0

	for index, row := range shown.Rows {
		weight := font.Normal

		if index == 0 {
			weight = font.SemiBold
		}

		first := slot
		slot += len(row)

		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			cells := make([]layout.FlexChild, 0, len(row))

			for column, spans := range row {
				cells = append(cells, layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Inset{Top: cellPadding, Bottom: cellPadding, Right: cellPadding}.Layout(gtx, func(gtx Context) Dimensions {
						return shown.text(ui, gtx, first+column, spans, ui.Th.TextSize, weight, open)
					})
				}))
			}

			dims := layout.Flex{}.Layout(gtx, cells...)
			kit.Rect(gtx, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), ui.Th.Divider)
			return dims
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
