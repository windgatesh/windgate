package vault

import (
	"slices"
	"strings"
)

const FolderSep = "/"

func CleanFolder(path string) string {
	var parts []string

	for _, location := range strings.Split(path, FolderSep) {
		if location = strings.TrimSpace(location); location != "" && location != "." && location != ".." {
			parts = append(parts, location)
		}
	}

	return strings.Join(parts, FolderSep)
}

func FolderParent(path string) string {
	index := strings.LastIndex(path, FolderSep)

	if index < 0 {
		return ""
	}

	return path[:index]
}

func FolderName(path string) string {
	return path[strings.LastIndex(path, FolderSep)+1:]
}

func InFolder(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, folder+FolderSep)
}

func reparent(path, from, to string) string {
	if !InFolder(path, from) {
		return path
	}

	return CleanFolder(to + strings.TrimPrefix(path, from))
}

func (data Data) AllFolders() []string {
	seen := map[string]struct{}{}
	add := func(path string) {
		for path = CleanFolder(path); path != ""; path = FolderParent(path) {
			seen[path] = struct{}{}
		}
	}

	for _, folder := range data.Folders {
		add(folder)
	}

	for _, team := range data.Teams {
		add(team.Folder)
	}

	for _, host := range data.Hosts {
		add(host.Group)
	}

	out := make([]string, 0, len(seen))

	for file := range seen {
		out = append(out, file)
	}

	data.sortFolders(out)
	return out
}

func (vault *Vault) CreateFolder(path string) error {
	path = CleanFolder(path)

	if path == "" {
		return nil
	}

	if !vault.Snapshot().CanEditFolder(path) {
		return ErrTeamReadOnly
	}

	return vault.update(func(data *Data) {
		if !slices.Contains(data.Folders, path) {
			data.Folders = append(data.Folders, path)
		}
	})
}

func (vault *Vault) RenameFolder(from, to string) error {
	from, to = CleanFolder(from), CleanFolder(to)

	if from == "" || to == "" || from == to || InFolder(to, from) {
		return nil
	}

	data := vault.Snapshot()
	source, _ := data.TeamAt(from)
	target, _ := data.TeamAt(to)

	if source.ID != target.ID || source.Folder == from && source.ID != "" {
		return ErrTeamFolder
	}

	if !data.CanEditFolder(from) {
		return ErrTeamReadOnly
	}

	return vault.update(func(data *Data) {
		for index, folder := range data.Folders {
			data.Folders[index] = reparent(CleanFolder(folder), from, to)
		}

		if !slices.Contains(data.Folders, to) {
			data.Folders = append(data.Folders, to)
		}

		if parent := FolderParent(from); parent != "" && !slices.Contains(data.Folders, parent) {
			data.Folders = append(data.Folders, parent)
		}

		data.Folders = compactFolders(data.Folders)

		for index, folder := range data.Collapsed {
			data.Collapsed[index] = reparent(folder, from, to)
		}

		if FolderParent(from) != FolderParent(to) {
			data.Arranged = slices.DeleteFunc(data.Arranged, func(folder string) bool { return folder == from })
		}

		for index, folder := range data.Arranged {
			data.Arranged[index] = reparent(folder, from, to)
		}

		data.Arranged = compactFolders(data.Arranged)

		for index := range data.Hosts {
			data.Hosts[index].Group = reparent(CleanFolder(data.Hosts[index].Group), from, to)
		}
	})
}

func (vault *Vault) DeleteFolder(path string) error {
	path = CleanFolder(path)

	if path == "" {
		return nil
	}

	if !vault.Snapshot().CanEditFolder(path) {
		return ErrTeamFolder
	}

	parent := FolderParent(path)

	return vault.update(func(data *Data) {
		data.Folders = slices.DeleteFunc(data.Folders, func(file string) bool { return InFolder(CleanFolder(file), path) })
		data.Collapsed = slices.DeleteFunc(data.Collapsed, func(folder string) bool { return InFolder(folder, path) })
		data.Arranged = slices.DeleteFunc(data.Arranged, func(folder string) bool { return InFolder(folder, path) })

		for index := range data.Hosts {
			if InFolder(CleanFolder(data.Hosts[index].Group), path) {
				data.Hosts[index].Group, data.Hosts[index].Position = parent, 0
			}
		}
	})
}

func (vault *Vault) CollapseFolder(path string, collapsed bool) error {
	path = CleanFolder(path)

	if path == "" || slices.Contains(vault.Snapshot().Collapsed, path) == collapsed {
		return nil
	}

	return vault.update(func(data *Data) {
		existing := data.AllFolders()
		data.Collapsed = slices.DeleteFunc(data.Collapsed, func(folder string) bool {
			return folder == path || !slices.Contains(existing, folder)
		})

		if collapsed {
			data.Collapsed = append(data.Collapsed, path)
		}
	})
}

func (vault *Vault) MoveHost(id, folder string) error {
	_, err := vault.moveHost(id, folder)
	return err
}

func (vault *Vault) moveHost(id, folder string) (Host, error) {
	folder = CleanFolder(folder)
	host, known := vault.Host(id)

	if !known || CleanFolder(host.Group) == folder {
		return host, nil
	}

	host.Group = folder
	return vault.SaveHost(host)
}

func compactFolders(in []string) []string {
	out := in[:0]
	seen := map[string]struct{}{}

	for _, file := range in {
		if _, ok := seen[file]; ok || file == "" {
			continue
		}

		seen[file] = struct{}{}
		out = append(out, file)
	}

	return out
}
