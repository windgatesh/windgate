package desktop

import (
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/desktop/base"
)

const (
	alertCenter = 0.82
	alertRadius = 0.28
	alertGap    = 0.08
	stemWidth   = 0.32
	stemTop     = 0.6
	stemBottom  = 0.12
	pointCenter = 0.44
)

func (app *App) osIcon(pane *Pane) (*icons.Icon, color.NRGBA, bool) {
	host, ok := app.vault.Host(pane.origin.HostID)

	if !ok || app.settings.HostIcons != config.HostIconsOS {
		return nil, color.NRGBA{}, false
	}

	if _, known := icons.OS(host.OS); !known {
		return nil, color.NRGBA{}, false
	}

	icon, tint := base.HostIcon(app.settings, host.OS)
	return icon, tint, true
}

func (app *App) osAlert(gtx Context, icon *icons.Icon, size unit.Dp, tint color.NRGBA) Dimensions {
	th := app.th()
	side := float32(gtx.Dp(size))
	center := f32.Pt(side*alertCenter, side*alertCenter)
	radius := side * alertRadius

	around := clip.Outline{Path: outsideCircle(gtx, side, center, radius+max(side*alertGap, 1))}.Op().Push(gtx.Ops)
	dims := icon.Layout(gtx, size, tint)
	around.Pop()

	mark := theme.Solid(th.Window)
	mark.A = tint.A
	fillCircle(gtx, center, radius, kit.Fade(th.Danger, float32(tint.A)/math.MaxUint8))
	half := radius * stemWidth / 2
	paint.FillShape(gtx.Ops, mark, clip.Outline{Path: bar(gtx, center.X-half, center.Y-radius*stemTop, center.X+half, center.Y+radius*stemBottom)}.Op())
	fillCircle(gtx, center.Add(f32.Pt(0, radius*pointCenter)), half*1.15, mark)
	return dims
}

func outsideCircle(gtx Context, side float32, center f32.Point, radius float32) clip.PathSpec {
	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(f32.Pt(-side, -side))
	outline.LineTo(f32.Pt(2*side, -side))
	outline.LineTo(f32.Pt(2*side, 2*side))
	outline.LineTo(f32.Pt(-side, 2*side))
	outline.Close()
	outline.MoveTo(center.Add(f32.Pt(radius, 0)))
	outline.ArcTo(center, center, -2*math.Pi)
	outline.Close()
	return outline.End()
}

func fillCircle(gtx Context, center f32.Point, radius float32, tint color.NRGBA) {
	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(center.Add(f32.Pt(radius, 0)))
	outline.ArcTo(center, center, 2*math.Pi)
	outline.Close()
	paint.FillShape(gtx.Ops, tint, clip.Outline{Path: outline.End()}.Op())
}

func bar(gtx Context, left, top, right, bottom float32) clip.PathSpec {
	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(f32.Pt(left, top))
	outline.LineTo(f32.Pt(right, top))
	outline.LineTo(f32.Pt(right, bottom))
	outline.LineTo(f32.Pt(left, bottom))
	outline.Close()
	return outline.End()
}
