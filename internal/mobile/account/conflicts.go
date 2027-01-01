package account

import (
	"context"
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/accountsync"
	"github.com/windgatesh/windgate/internal/core/cloudsync"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

const (
	thisDevice   = "This device"
	hiddenSecret = "••••••••"
	emptyValue   = "—"
	valueLines   = 3
)

type Conflicts struct {
	app     Host
	list    widget.List
	items   []cloudsync.Conflict
	index   int
	choices cloudsync.Choices
	mine    widget.Clickable
	theirs  widget.Clickable
	done    chan error
	problem string
}

func NewConflicts(app Host, items []cloudsync.Conflict) *Conflicts {
	return &Conflicts{app: app, items: items, choices: cloudsync.Choices{}}
}

func (conflicts *Conflicts) Title() string { return "Choose a version" }

func (conflicts *Conflicts) Layout(gtx Context) Dimensions {
	toolkit := conflicts.app.Kit()
	conflicts.poll()

	if conflicts.mine.Clicked(gtx) {
		conflicts.choose(false)
	}

	if conflicts.theirs.Clicked(gtx) {
		conflicts.choose(true)
	}

	current := conflicts.items[min(conflicts.index, len(conflicts.items)-1)]
	fields := current.Fields()
	caption := current.Title

	if len(conflicts.items) > 1 {
		caption = fmt.Sprintf("%s · %d of %d", current.Title, min(conflicts.index+1, len(conflicts.items)), len(conflicts.items))
	}

	children := []ui.Widget{
		func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, caption) },
		conflicts.side(thisDevice, current.LocalDeleted(), fields, false),
		conflicts.side(current.Device, current.RemoteDeleted(), fields, true),
	}

	if conflicts.done != nil {
		children = append(children, func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, "Saving your choices…") })
	}

	if conflicts.problem != "" {
		children = append(children, func(gtx Context) Dimensions { return problem(gtx, toolkit, conflicts.problem) })
	}

	return ui.Page(gtx, &conflicts.list, children...)
}

func (conflicts *Conflicts) choose(remote bool) {
	if conflicts.done != nil {
		return
	}

	current := min(conflicts.index, len(conflicts.items)-1)
	conflicts.choices[conflicts.items[current].Key()] = remote
	conflicts.index = current + 1

	if conflicts.index < len(conflicts.items) {
		return
	}

	app, choices, done := conflicts.app, conflicts.choices, make(chan error, 1)
	conflicts.done, conflicts.problem = done, ""

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), networkTimeout)
		defer cancel()
		defer app.Invalidate()
		_, err := app.CloudSync().Resolve(ctx, choices)
		done <- err
	}()
}

func (conflicts *Conflicts) poll() {
	select {
	case err := <-conflicts.done:
		conflicts.done = nil

		if err != nil {
			conflicts.problem = accountsync.Explain(err)
			return
		}

		conflicts.app.Pop()
	default:
	}
}

func (conflicts *Conflicts) side(name string, deleted bool, fields []cloudsync.FieldChange, remote bool) ui.Widget {
	toolkit := conflicts.app.Kit()
	click, label := &conflicts.mine, "Keep this version"

	if remote {
		click, label = &conflicts.theirs, "Use this version"
	}

	rows := []ui.Widget{}

	if deleted {
		rows = append(rows, func(gtx Context) Dimensions { return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Deleted"}) })
		fields = nil
	}

	for _, field := range fields {
		value := field.Local

		if remote {
			value = field.Remote
		}

		rows = append(rows, func(gtx Context) Dimensions { return change(gtx, toolkit, field, value) })
	}

	rows = append(rows, func(gtx Context) Dimensions {
		return ui.ActionRow(gtx, toolkit, click, icons.Check, label, ui.Primary)
	})

	return func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, name, rows...) }
}

func change(gtx Context, toolkit *kit.Kit, field cloudsync.FieldChange, value string) Dimensions {
	shown := value

	switch {
	case value == "":
		shown = emptyValue
	case field.Secret:
		shown = hiddenSecret
	}

	return layout.Inset{Left: ui.Gutter, Right: ui.Gutter, Top: 10, Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: toolkit.Th.TextMuted, MaxLines: 1}, field.Name)
			}),
			layout.Rigid(ui.Gap(2)),
			layout.Rigid(func(gtx Context) Dimensions {
				return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBody, MaxLines: valueLines}, shown)
			}),
		)
	})
}
