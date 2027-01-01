package vault

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	TeamUse  = "use"
	TeamEdit = "edit"

	teamFolderFallback = "Team"
)

var (
	ErrSharing      = errors.New("vault: this shares the host with a team")
	ErrUnsharing    = errors.New("vault: this takes the host away from a team")
	ErrTeamReadOnly = errors.New("you can use this team's servers, not change them")
	ErrTeamFolder   = errors.New("folders can't move in or out of a team")
	ErrJumpOutside  = errors.New("its jump host isn't in the team")
	ErrJumpUsed     = errors.New("other servers of the team connect through it")
)

type Team struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Folder  string `json:"folder"`
	Access  string `json:"access"`
	Key     []byte `json:"key,omitempty"`
	Epoch   int64  `json:"epoch,omitempty"`
	Version string `json:"version,omitempty"`
	Base    *Data  `json:"base,omitempty"`
	Content *Data  `json:"-"`
}

func (team Team) Ready() bool {
	return len(team.Key) > 0
}

func (team Team) Editable() bool {
	return team.Ready() && team.Access == TeamEdit
}

func (data Data) TeamAt(folder string) (Team, bool) {
	folder = CleanFolder(folder)
	index := slices.IndexFunc(data.Teams, func(team Team) bool { return InFolder(folder, team.Folder) })

	if index < 0 {
		return Team{}, false
	}

	return data.Teams[index], true
}

func (data Data) team(id string) (Team, bool) {
	index := slices.IndexFunc(data.Teams, func(team Team) bool { return id != "" && team.ID == id })

	if index < 0 {
		return Team{}, false
	}

	return data.Teams[index], true
}

func (data Data) readOnly(id string) bool {
	team, known := data.team(id)
	return known && !team.Editable()
}

func (data Data) CanEdit(host Host) bool {
	return !data.readOnly(host.Team)
}

func (data Data) CanEditKey(key Key) bool {
	return !data.readOnly(key.Team)
}

func (data Data) CanEditFolder(path string) bool {
	team, shared := data.TeamAt(path)
	return !shared || (team.Editable() && CleanFolder(path) != team.Folder)
}

func (data Data) CanAddTo(path string) bool {
	team, shared := data.TeamAt(path)
	return !shared || team.Editable()
}

func (data Data) EditableTeams() []Team {
	return slices.DeleteFunc(slices.Clone(data.Teams), func(team Team) bool { return !team.Editable() })
}

func (data Data) TeamName(id string) string {
	team, _ := data.team(id)
	return team.Name
}

func (data Data) Personal() Data {
	shared := func(path string) bool {
		_, found := data.TeamAt(path)
		return found
	}

	data.Hosts = slices.DeleteFunc(slices.Clone(data.Hosts), func(host Host) bool { return host.Team != "" })
	data.Keys = slices.DeleteFunc(slices.Clone(data.Keys), func(key Key) bool { return key.Team != "" })
	data.Folders = slices.DeleteFunc(slices.Clone(data.Folders), shared)
	data.Collapsed = slices.DeleteFunc(slices.Clone(data.Collapsed), shared)
	data.Arranged = slices.DeleteFunc(slices.Clone(data.Arranged), shared)
	data.Teams = nil
	return data
}

func (data Data) TeamContent(id string) Data {
	team, _ := data.team(id)
	content := Data{Version: data.Version}

	for _, host := range data.Hosts {
		if host.Team != id {
			continue
		}

		host.Group = strings.TrimPrefix(strings.TrimPrefix(CleanFolder(host.Group), team.Folder), FolderSep)
		host.Team, host.Position, host.LastUsed = "", 0, time.Time{}
		content.Hosts = append(content.Hosts, host)
	}

	for _, key := range data.Keys {
		if key.Team == id {
			key.Team = ""
			content.Keys = append(content.Keys, key)
		}
	}

	return content
}

func (vault *Vault) Shares(host Host) (Team, bool) {
	data := vault.Snapshot()
	team, shared := data.TeamAt(host.Group)

	if !shared {
		return Team{}, false
	}

	saved, known := vault.Host(host.ID)
	key, hasKey := vault.Key(host.KeyID)
	return team, (known && saved.Team != team.ID) || (host.Auth == AuthKey && hasKey && key.Team != team.ID)
}

func (vault *Vault) ShareHost(host Host) (Host, error) {
	team, shared := vault.Snapshot().TeamAt(host.Group)
	key, hasKey := vault.Key(host.KeyID)

	if !shared || host.Auth != AuthKey || !hasKey || key.Team == team.ID {
		return vault.saveHost(host, true)
	}

	if err := vault.checkTeams(host, true); err != nil {
		return host, err
	}

	copied := vault.sharedCopy(key, team.ID)

	if copied.ID == "" {
		key.ID, key.Team = "", team.ID
		var err error

		if copied, err = vault.SaveKey(key); err != nil {
			return host, err
		}
	}

	host.KeyID = copied.ID
	return vault.saveHost(host, true)
}

func (data *Data) renewHost(from, to string) {
	data.Hosts = slices.DeleteFunc(data.Hosts, func(host Host) bool { return host.ID == from })

	for index := range data.Hosts {
		if data.Hosts[index].JumpID == from {
			data.Hosts[index].JumpID = to
		}
	}

	for index := range data.Forwards {
		if data.Forwards[index].HostID == from {
			data.Forwards[index].HostID = to
		}
	}

	for index := range data.Triggers {
		if data.Triggers[index].HostID == from {
			data.Triggers[index].HostID = to
		}
	}
}

func (vault *Vault) sharedCopy(key Key, team string) Key {
	for _, saved := range vault.Snapshot().Keys {
		if saved.Team == team && saved.Public == key.Public && saved.Private == key.Private {
			return saved
		}
	}

	return Key{}
}

func (vault *Vault) checkTeams(host Host, agreed bool) error {
	data := vault.Snapshot()

	team, shared := data.TeamAt(host.Group)
	saved, known := vault.Host(host.ID)

	if known && !data.CanEdit(saved) {
		return ErrTeamReadOnly
	}

	through := func(other Host) bool { return other.Team == saved.Team && other.JumpID == saved.ID }

	if known && saved.Team != "" && saved.Team != team.ID && slices.ContainsFunc(data.Hosts, through) {
		return ErrJumpUsed
	}

	if known && saved.Team != "" && !shared && !agreed {
		return ErrUnsharing
	}

	if !shared {
		return nil
	}

	if !team.Editable() {
		return ErrTeamReadOnly
	}

	if jump, known := vault.Host(host.JumpID); known && jump.Team != team.ID {
		return ErrJumpOutside
	}

	if _, asks := vault.Shares(host); asks && !agreed {
		return ErrSharing
	}

	return nil
}

func (vault *Vault) ApplyTeams(teams []Team, revision uint64) error {
	if vault.Revision() != revision {
		return ErrChangedDuringSync
	}

	return vault.update(func(data *Data) { data.placeTeams(teams) })
}

func (data *Data) placeTeams(teams []Team) {
	local := make(map[string]Host, len(data.Hosts))

	for _, host := range data.Hosts {
		local[host.ID] = host
	}

	previous := *data
	personal := previous.Personal()
	data.Hosts, data.Keys = personal.Hosts, personal.Keys
	data.Teams = make([]Team, 0, len(teams))

	for _, team := range teams {
		saved, known := previous.team(team.ID)
		content := team.Content

		if content == nil {
			kept := previous.TeamContent(team.ID)
			content = &kept
		}

		team.Folder = data.teamFolder(team.Name, personal)
		team.Content = nil
		data.Teams = append(data.Teams, team)

		if known && saved.Folder != team.Folder {
			data.followTeam(saved.Folder, team.Folder)
		}

		for _, host := range content.Hosts {
			here := local[host.ID]
			host.Group = CleanFolder(team.Folder + FolderSep + host.Group)
			host.Team, host.Position, host.LastUsed = team.ID, here.Position, here.LastUsed

			if host.OS == "" {
				host.OS = here.OS
			}

			data.Hosts = append(data.Hosts, host)
		}

		for _, key := range content.Keys {
			key.Team = team.ID
			data.Keys = append(data.Keys, key)
		}
	}

	for _, gone := range previous.Teams {
		if _, kept := data.team(gone.ID); !kept {
			data.forgetTeamFolder(gone.Folder)
		}
	}

	data.Forwards = slices.DeleteFunc(data.Forwards, func(forward Forward) bool {
		was, known := local[forward.HostID]
		return known && was.Team != "" && !slices.ContainsFunc(data.Hosts, func(host Host) bool { return host.ID == forward.HostID })
	})
}

func (data *Data) teamFolder(name string, personal Data) string {
	name = CleanFolder(strings.ReplaceAll(name, FolderSep, "-"))

	if name == "" {
		name = teamFolderFallback
	}

	taken := personal.AllFolders()

	for count := 1; ; count++ {
		folder := name

		if count > 1 {
			folder = name + " " + strconv.Itoa(count)
		}

		if _, used := data.TeamAt(folder); !used && !slices.Contains(taken, folder) {
			return folder
		}
	}
}

func (data *Data) followTeam(from, to string) {
	for _, list := range [][]string{data.Folders, data.Collapsed, data.Arranged} {
		for index, folder := range list {
			list[index] = reparent(folder, from, to)
		}
	}
}

func (data *Data) forgetTeamFolder(path string) {
	inside := func(folder string) bool {
		_, shared := data.TeamAt(folder)
		return InFolder(folder, path) && !shared
	}

	data.Folders = slices.DeleteFunc(data.Folders, inside)
	data.Collapsed = slices.DeleteFunc(data.Collapsed, inside)
	data.Arranged = slices.DeleteFunc(data.Arranged, inside)
}
