package onboarding

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	footerGap    = unit.Dp(30)
	footerHeight = unit.Dp(34)
	footerOrder  = firstRow + 3
	ghostInset   = 14
	nextWidth    = unit.Dp(134)
)

type bar struct {
	skip kit.Anim
}

func (intro *Intro) placeBar(gtx Context, step int) {
	content := func(gtx Context) Dimensions { return intro.footer(gtx, step) }

	if intro.former == stepHome || intro.step == stepHome {
		content = intro.rise(footerOrder, content)
	}

	content(gtx)
}

func (intro *Intro) footer(gtx Context, step int) Dimensions {
	ui := intro.app.Kit()
	next := "Continue"

	if step == stepDone {
		next = "Open Windgate"
	}

	skip := intro.bar.skip.Animate(gtx, kit.B2F(step < stepDone), kit.Normal)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			defer op.Offset(image.Pt(-gtx.Dp(ghostInset), 0)).Push(gtx.Ops).Pop()
			return ui.Button(gtx, &intro.back, kit.Ghost, nil, "Back")
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)} }),
	}

	if skip > 0 {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return slide(gtx, skip, 0, func(gtx Context) Dimensions { return ui.Button(gtx, &intro.skip, kit.Ghost, nil, "Skip") })
		}), layout.Rigid(kit.Gap(8)))
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(nextWidth)
		return ui.Button(gtx, &intro.next, kit.Primary, nil, next)
	}))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
