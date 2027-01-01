package sharing

import (
	"errors"
	"fmt"

	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	accessUse  = "Use"
	accessEdit = "Edit"
)

type Question struct {
	Title   string
	Message string
	Action  string
	Danger  bool
}

func Ask(data vault.Data, host vault.Host, reason error) (Question, bool) {
	if errors.Is(reason, vault.ErrUnsharing) {
		return Question{
			Title:   "Take out of " + teamOf(data, host.ID) + "?",
			Message: "“" + host.Title() + "” will be only yours. The rest of the team loses it.",
			Action:  "Take out",
			Danger:  true,
		}, true
	}

	if !errors.Is(reason, vault.ErrSharing) {
		return Question{}, false
	}

	team, _ := data.TeamAt(host.Group)
	return Question{Title: "Share with " + team.Name + "?", Message: "Everyone in the team gets “" + host.Title() + "”" + secretOf(host) + ".", Action: "Share"}, true
}

func teamOf(data vault.Data, id string) string {
	for _, host := range data.Hosts {
		if host.ID == id {
			return data.TeamName(host.Team)
		}
	}

	return ""
}

func secretOf(host vault.Host) string {
	switch {
	case host.Auth == vault.AuthKey && host.KeyID != "":
		return " and its key"
	case host.Auth == vault.AuthPassword && host.Password != "":
		return " and its password"
	}

	return ""
}

func About(data vault.Data, team vault.Team) string {
	if !team.Ready() {
		return "Waiting for a teammate to open Windgate"
	}

	content := data.TeamContent(team.ID)
	return counted(len(content.Hosts), "server") + " · " + counted(len(content.Keys), "key")
}

func Access(team vault.Team) string {
	if team.Access == vault.TeamEdit {
		return accessEdit
	}

	return accessUse
}

func counted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", count, noun)
}
