package hosts

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/sharing"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/keys"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

const (
	authPassword = iota
	authKey
)

const (
	portWidth = unit.Dp(96)
	noTeam    = "Only me"
)

var authLabels = []string{"Password", "SSH key"}

const agentNote = "This host signs in with the SSH agent on your computer. Choose Password or SSH key to sign in from this phone."

type Editor struct {
	app   ui.Host
	host  vault.Host
	isNew bool

	label     widget.Editor
	address   widget.Editor
	port      widget.Editor
	user      widget.Editor
	password  widget.Editor
	folder    widget.Editor
	startup   widget.Editor
	auth      ui.Segmented
	startAuth int
	authSet   bool
	keyID     string
	pick      widget.Clickable
	pickTeam  widget.Clickable
	more      ui.Disclosure
	reveal    widget.Clickable
	shown     bool

	save   widget.Clickable
	remove widget.Clickable
	list   widget.List
	tried  bool
}

func NewEditor(app ui.Host, host vault.Host) *Editor {
	editor := &Editor{app: app, host: host, isNew: host.ID == "", keyID: host.KeyID}
	ui.SetupField(&editor.label, key.HintAny, false)
	ui.SetupField(&editor.address, key.HintURL, false)
	ui.SetupField(&editor.port, key.HintNumeric, false)
	ui.SetupField(&editor.user, key.HintEmail, false)
	ui.SetupField(&editor.password, key.HintPassword, true)
	ui.SetupField(&editor.folder, key.HintAny, false)
	ui.SetupField(&editor.startup, key.HintPassword, false)

	editor.label.SetText(host.Label)
	editor.address.SetText(host.Address)
	editor.user.SetText(host.Username)
	editor.password.SetText(host.Password)
	editor.folder.SetText(host.Group)
	editor.startup.SetText(host.StartupCommand)

	if host.Port != 0 && host.Port != 22 {
		editor.port.SetText(strconv.Itoa(host.Port))
	}

	if host.Auth == vault.AuthKey {
		editor.auth.Value = authKey
	}

	editor.startAuth = editor.auth.Value
	editor.more.Open = host.Group != "" || host.StartupCommand != ""
	return editor
}

func (editor *Editor) keepsAgent() bool {
	return editor.host.Auth == vault.AuthAgent && !editor.authSet && editor.password.Text() == editor.host.Password
}

func authFor(keepAgent bool, choice int, keyID, password string) (string, string, string) {
	switch {
	case keepAgent:
		return vault.AuthAgent, "", ""
	case choice == authKey:
		return vault.AuthKey, keyID, ""
	}

	return vault.AuthPassword, "", password
}

func (editor *Editor) Title() string {
	if editor.isNew {
		return "New host"
	}

	return "Edit host"
}

func (editor *Editor) Submit() ui.Submit {
	return ui.Submit{Label: "Save", Click: &editor.save, Do: editor.submit}
}

func (editor *Editor) Layout(gtx Context) Dimensions {
	toolkit := editor.app.Kit()

	if editor.reveal.Clicked(gtx) {
		editor.shown = !editor.shown

		if editor.shown {
			editor.password.Mask = 0
		} else {
			editor.password.Mask = '•'
		}
	}

	if editor.remove.Clicked(gtx) {
		confirmDelete(editor.app, editor.host, editor.app.Pop)
	}

	if editor.auth.Value != editor.startAuth {
		editor.authSet = true
	}

	saved := editor.app.Data().Keys
	addrErr := editor.tried && editor.addressError()
	portErr := editor.portError()
	userErr := editor.userError()
	keyErr := editor.tried && editor.keyError(saved)

	if editor.pick.Clicked(gtx) {
		editor.app.ShowSheet(editor.keySheet(saved))
	}

	entry := func(field *widget.Editor, options ui.FormOpts) ui.Widget {
		return func(gtx Context) Dimensions { return ui.Entry(gtx, toolkit, field, options) }
	}

	caption := func(text string) ui.Widget {
		return func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, text) }
	}

	problem := func(text string) ui.Widget {
		return func(gtx Context) Dimensions { return ui.Problem(gtx, toolkit, text) }
	}

	children := []ui.Widget{
		entry(&editor.label, ui.FormOpts{Hint: "Name (optional)"}),
		entry(&editor.address, ui.FormOpts{Hint: "server.example.com", Invalid: addrErr}),
		func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, entry(&editor.user, ui.FormOpts{Hint: "Username", Invalid: userErr})),
				layout.Rigid(ui.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(portWidth)
					return ui.Entry(gtx, toolkit, &editor.port, ui.FormOpts{Hint: "22", Invalid: portErr})
				}),
			)
		},
	}

	switch {
	case addrErr:
		children = append(children, problem("Enter the server's address or name."))
	case portErr:
		children = append(children, problem("Use a port between 1 and 65535."))
	case userErr:
		children = append(children, problem("Usernames can't contain spaces."))
	}

	children = append(children, func(gtx Context) Dimensions { return editor.auth.Layout(gtx, toolkit, authLabels) })

	if editor.keepsAgent() {
		children = append(children, caption(agentNote))
	}

	switch {
	case editor.auth.Value == authPassword:
		children = append(children, entry(&editor.password, ui.FormOpts{Hint: "Password, or ask each time", Trailing: editor.eye}))
	case len(saved) == 0:
		children = append(children, caption("There are no SSH keys yet. Create or import one in the Keys tab, then pick it here."))
	default:
		children = append(children, func(gtx Context) Dimensions {
			return ui.Pick(gtx, toolkit, &editor.pick, "Key", editor.keyName(saved), keyErr)
		})
	}

	if keyErr {
		children = append(children, problem("Choose the key this host signs in with."))
	}

	children = append(children, func(gtx Context) Dimensions {
		return editor.more.Layout(gtx, toolkit, "More options", func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(editor.teamField),
				layout.Rigid(entry(&editor.folder, ui.FormOpts{Hint: "Folder"})),
				layout.Rigid(ui.Gap(10)),
				layout.Rigid(entry(&editor.startup, ui.FormOpts{Hint: "Command on connect", Mono: true})),
			)
		})
	})

	if !editor.isNew {
		children = append(children, func(gtx Context) Dimensions {
			return ui.ActionRow(gtx, toolkit, &editor.remove, icons.Delete, "Delete host", ui.Destructive)
		})
	}

	return ui.Entries(gtx, &editor.list, children...)
}

func (editor *Editor) eye(gtx Context) Dimensions {
	toolkit := editor.app.Kit()
	icon := icons.Visibility

	if editor.shown {
		icon = icons.VisibilityOff
	}

	return ui.IconButton(gtx, toolkit, &editor.reveal, icon, "Show or hide the password", toolkit.Th.TextMuted)
}

func (editor *Editor) keyName(saved []vault.Key) string {
	for _, stored := range saved {
		if stored.ID == editor.keyID {
			return stored.Label
		}
	}

	return "Choose"
}

func (editor *Editor) keySheet(saved []vault.Key) *ui.Sheet {
	items := make([]ui.SheetItem, len(saved))

	for index, stored := range saved {
		items[index] = ui.SheetItem{Icon: icons.LucideKey, Label: stored.Label, Value: keys.KeyType(stored), Do: func() { editor.keyID = stored.ID }}
	}

	return &ui.Sheet{Title: "Key", Items: items}
}

func (editor *Editor) portError() bool {
	text := strings.TrimSpace(editor.port.Text())

	if text == "" {
		return false
	}

	number, err := strconv.Atoi(text)
	return err != nil || number < 1 || number > 65535
}

func (editor *Editor) addressError() bool {
	text := strings.TrimSpace(editor.address.Text())
	return text == "" || strings.ContainsFunc(text, unicode.IsSpace)
}

func (editor *Editor) userError() bool {
	return strings.ContainsFunc(strings.TrimSpace(editor.user.Text()), unicode.IsSpace)
}

func (editor *Editor) keyError(saved []vault.Key) bool {
	if editor.keepsAgent() || editor.auth.Value != authKey {
		return false
	}

	return !slices.ContainsFunc(saved, func(stored vault.Key) bool { return stored.ID == editor.keyID })
}

func (editor *Editor) submit() {
	editor.tried = true
	addr := strings.TrimSpace(editor.address.Text())

	if editor.addressError() || editor.portError() || editor.userError() || editor.keyError(editor.app.Data().Keys) {
		return
	}

	host := editor.host
	host.Label = strings.TrimSpace(editor.label.Text())
	host.Address = addr
	host.Username = strings.TrimSpace(editor.user.Text())
	host.Group = strings.TrimSpace(editor.folder.Text())
	host.StartupCommand = strings.TrimSpace(editor.startup.Text())
	host.Port = 22

	if text := strings.TrimSpace(editor.port.Text()); text != "" {
		host.Port, _ = strconv.Atoi(text)
	}

	host.Auth, host.KeyID, host.Password = authFor(editor.keepsAgent(), editor.auth.Value, editor.keyID, editor.password.Text())

	_, err := editor.app.Vault().SaveHost(host)

	if question, asks := sharing.Ask(editor.app.Data(), host, err); asks {
		editor.ask(host, question)
		return
	}

	editor.finish(err)
}

func (editor *Editor) ask(host vault.Host, question sharing.Question) {
	editor.app.Ask(&ui.Dialog{
		Title:   question.Title,
		Message: question.Message,
		Confirm: question.Action,
		Cancel:  "Cancel",
		Danger:  question.Danger,
		Reply: func(ok bool, _ string) {
			if !ok {
				return
			}

			_, err := editor.app.Vault().ShareHost(host)
			editor.finish(err)
		},
	})
}

func (editor *Editor) finish(err error) {
	if err != nil {
		editor.app.Notify("Couldn't save the host", ui.Sentence(err))
		return
	}

	editor.app.Pop()
}

func (editor *Editor) teamField(gtx Context) Dimensions {
	teams := editor.app.Data().EditableTeams()

	if len(teams) == 0 {
		return Dimensions{}
	}

	if editor.pickTeam.Clicked(gtx) {
		editor.app.ShowSheet(editor.teamSheet(teams))
	}

	return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions {
		name := noTeam

		if team, shared := editor.app.Data().TeamAt(editor.folder.Text()); shared {
			name = team.Name
		}

		return ui.Pick(gtx, editor.app.Kit(), &editor.pickTeam, "Team", name, false)
	})
}

func (editor *Editor) teamSheet(teams []vault.Team) *ui.Sheet {
	items := []ui.SheetItem{{Icon: icons.LucideUser, Label: noTeam, Do: func() {
		if _, shared := editor.app.Data().TeamAt(editor.folder.Text()); shared {
			editor.folder.SetText("")
		}
	}}}

	for _, team := range teams {
		items = append(items, ui.SheetItem{Icon: icons.LucideUsers, Label: team.Name, Do: func() { editor.folder.SetText(team.Folder) }})
	}

	return &ui.Sheet{Title: "Team", Items: items}
}

func Icon(settings config.Settings, host vault.Host) (*icons.Icon, color.NRGBA) {
	if settings.HostIcons == config.HostIconsTerminal {
		return icons.Terminal, color.NRGBA{}
	}

	brand, ok := icons.OS(host.OS)

	if !ok {
		return icons.Terminal, color.NRGBA{}
	}

	if settings.HostIconTint == config.HostIconTintMono {
		return brand.Icon, color.NRGBA{}
	}

	return brand.Icon, brand.Color
}
