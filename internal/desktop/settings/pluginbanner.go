package settings

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/silk"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/common/themegrid"
	"github.com/windgatesh/windgate/internal/core/apptheme"
)

const (
	bannerPixels = 1920
	bannerTop    = unit.Dp(96)
	bannerBottom = unit.Dp(44)
	bannerZoom   = 0.06
	bannerLow    = 0.7
	bannerFolds  = 600

	scrimTop   = 0.08
	scrimGlass = 0.6
	scrimCurve = 1.8
	scrimSteps = 12

	tileSize   = unit.Dp(104)
	tileIcon   = unit.Dp(44)
	tileRadius = unit.Dp(18)
	tileGap    = unit.Dp(24)
	tileGrow   = 0.12
	titleSize  = unit.Sp(30)
	metaShade  = 0.72
)

const (
	enterTime  = 700 * time.Millisecond
	enterSpan  = 0.6
	enterShift = unit.Dp(-22)

	enterTile    = 0.05
	enterTitle   = 0.1
	enterMeta    = 0.17
	enterText    = 0.24
	enterButtons = 0.31
	enterBody    = 0.4
)

type banner struct {
	silk    silk.Silk
	picture paint.ImageOp
	loaded  bool
	appear  kit.Anim
}

func (banner *banner) show(picture image.Image) {
	banner.loaded = picture != nil

	if banner.loaded {
		banner.picture = paint.NewImageOp(picture)
		banner.appear.Set(0)
	}
}

func partOf(entered, from float32) float32 {
	return min(max((entered-from)/enterSpan, 0), 1)
}

func enterPart(gtx Context, entered, from float32, content layout.Widget) Dimensions {
	return kit.Rise(gtx, partOf(entered, from), image.Pt(gtx.Dp(enterShift), 0), content)
}

func foldsOf(id string) float64 {
	sum := fnv.New32a()
	sum.Write([]byte(id))
	return float64(sum.Sum32() % bannerFolds)
}

func dyeOf(th *theme.Theme, look *apptheme.Theme) silk.Dye {
	base, muted := theme.Solid(th.Background), theme.Solid(th.TextMuted)

	if look == nil {
		return silk.Dye{Base: base, Deep: muted, Second: kit.Lerp(muted, theme.Solid(th.Accent), 0.3)}
	}

	return silk.Dye{Base: base, Deep: rgb(look.Accent), Second: rgb(look.ANSI[4])}
}

func (view *pluginView) look() *apptheme.Theme {
	if len(view.listing.Looks) == 0 {
		return nil
	}

	return &view.listing.Looks[0]
}

func (view *pluginView) header(gtx Context, entered float32) Dimensions {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: bannerTop, Bottom: bannerBottom, Left: pageInsetSide, Right: pageInsetSide}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return view.tile(gtx, partOf(entered, enterTile)) }),
			layout.Rigid(kit.Gap(tileGap)),
			layout.Flexed(1, func(gtx Context) Dimensions { return view.summary(gtx, entered) }),
		)
	})
	call := macro.Stop()
	view.backdrop(gtx, dims.Size, entered)
	call.Add(gtx.Ops)
	return dims
}

func (view *pluginView) backdrop(gtx Context, size image.Point, entered float32) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	th := view.app.Kit().Th
	gtx.Constraints = layout.Exact(size)
	shown := float32(0)

	if view.banner.loaded {
		shown = view.banner.appear.Animate(gtx, 1, enterTime)
	}

	if shown < 1 {
		look := silk.Look{Dye: dyeOf(th, view.look()), Open: entered, Low: bannerLow, Strength: 1}
		view.banner.silk.Rest(gtx, look, foldsOf(view.listing.ID))
	}

	if view.banner.loaded {
		scale := 1 + bannerZoom*(1-shown)
		zoom := op.Affine(f32.AffineId().Scale(layout.FPt(size).Div(2), f32.Pt(scale, scale))).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, shown)
		paintCover(gtx, view.banner.picture, image.Rectangle{Max: size})
		fade.Pop()
		zoom.Pop()
	}

	view.scrim(gtx, size)
}

func (view *pluginView) scrim(gtx Context, size image.Point) {
	base := view.app.Kit().Th.Background
	most := float32(1)

	if base.A < 0xff {
		most = scrimGlass
	}

	cover := func(step int) color.NRGBA {
		left := 1 - float64(step)/scrimSteps
		return kit.Fade(theme.Solid(base), min(1-(1-scrimTop)*float32(math.Pow(left, scrimCurve)), most))
	}

	for step := range scrimSteps {
		from, to := size.Y*step/scrimSteps, size.Y*(step+1)/scrimSteps
		area := clip.Rect{Min: image.Pt(0, from), Max: image.Pt(size.X, to)}.Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(from)), Color1: cover(step), Stop2: f32.Pt(0, float32(to)), Color2: cover(step + 1)}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
	}
}

func (view *pluginView) tile(gtx Context, shown float32) Dimensions {
	th := view.app.Kit().Th
	size := image.Pt(gtx.Dp(tileSize), gtx.Dp(tileSize))
	box, radius := image.Rectangle{Max: size}, min(gtx.Dp(tileRadius), gtx.Dp(th.RadiusLarge)*2)
	scale := 1 - tileGrow*(1-shown)
	defer op.Affine(f32.AffineId().Scale(layout.FPt(size).Div(2), f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()

	if look := view.look(); look != nil {
		themegrid.Thumbnail(gtx, view.section.row(view.listing.ID).preview(*look), size, radius)
		kit.Border(gtx, box, radius, 1, th.Border)
		return Dimensions{Size: size}
	}

	kit.RRect(gtx, box, radius, theme.Solid(th.Raised(pluginTileLift)))
	kit.Border(gtx, box, radius, 1, th.Border)
	icon := gtx.Dp(tileIcon)
	defer op.Offset(size.Sub(image.Pt(icon, icon)).Div(2)).Push(gtx.Ops).Pop()
	icons.Plugin.Layout(gtx, tileIcon, th.Text)
	return Dimensions{Size: size}
}

func (view *pluginView) summary(gtx Context, entered float32) Dimensions {
	ui := view.app.Kit()
	th := ui.Th
	listing := view.listing
	meta := []string{listing.Author, listing.Version}

	if listing.License != "" {
		meta = append(meta, listing.License)
	}

	part := func(from float32, top unit.Dp, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Top: top}.Layout(gtx, func(gtx Context) Dimensions { return enterPart(gtx, entered, from, content) })
		})
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		part(enterTitle, 0, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: titleSize, Weight: font.SemiBold}, listing.Name)
		}),
		part(enterMeta, 4, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: kit.Fade(th.Text, metaShade)}, strings.Join(meta, "  ·  "))
		}),
		part(enterText, 10, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{MaxLines: 2}, listing.Description)
		}),
		part(enterButtons, 16, view.buttons),
	)
}

func (view *pluginView) buttons(gtx Context) Dimensions {
	ui := view.app.Kit()

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(view.action),
		layout.Rigid(kit.Gap(8)),
		layout.Rigid(func(gtx Context) Dimensions {
			if view.listing.Homepage == "" {
				return Dimensions{}
			}

			gtx.Constraints.Min.X = 0
			return ui.Button(gtx, &view.home, kit.Secondary, icons.Link, "Source code")
		}),
	)
}
