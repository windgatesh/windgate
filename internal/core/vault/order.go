package vault

import (
	"cmp"
	"slices"
	"strings"
)

func SortHosts(hosts []Host) {
	slices.SortStableFunc(hosts, func(first, second Host) int {
		placed := first.Position > 0

		if placed != (second.Position > 0) {
			if placed {
				return -1
			}

			return 1
		}

		return cmp.Or(
			cmp.Compare(first.Position, second.Position),
			strings.Compare(strings.ToLower(first.Title()), strings.ToLower(second.Title())),
		)
	})
}

func (data Data) IsArranged() bool {
	return len(data.Arranged) > 0 || slices.ContainsFunc(data.Hosts, func(host Host) bool { return host.Position > 0 })
}

func (vault *Vault) SortByName() error {
	return vault.update(func(data *Data) {
		data.Arranged = nil

		for index := range data.Hosts {
			data.Hosts[index].Position = 0
		}
	})
}

func (data Data) sortFolders(folders []string) {
	ranks := make(map[string]int, len(data.Arranged))

	for index, folder := range data.Arranged {
		ranks[folder] = index + 1
	}

	slices.SortFunc(folders, func(first, second string) int {
		left, right := strings.Split(first, FolderSep), strings.Split(second, FolderSep)
		level := 0

		for level < min(len(left), len(right)) && left[level] == right[level] {
			level++
		}

		if level == min(len(left), len(right)) {
			return cmp.Compare(len(left), len(right))
		}

		leftRank := ranks[strings.Join(left[:level+1], FolderSep)]
		rightRank := ranks[strings.Join(right[:level+1], FolderSep)]

		if (leftRank > 0) != (rightRank > 0) {
			return cmp.Compare(rightRank, leftRank)
		}

		return cmp.Or(
			cmp.Compare(leftRank, rightRank),
			strings.Compare(strings.ToLower(left[level]), strings.ToLower(right[level])),
			strings.Compare(left[level], right[level]),
		)
	})
}

func (vault *Vault) PlaceFolder(path, beside string, after bool) error {
	path, beside = CleanFolder(path), CleanFolder(beside)
	parent := FolderParent(beside)

	if path == beside || FolderParent(path) != parent {
		return nil
	}

	siblings := slices.DeleteFunc(vault.Snapshot().AllFolders(), func(folder string) bool { return FolderParent(folder) != parent })

	if !slices.Contains(siblings, path) || !slices.Contains(siblings, beside) {
		return nil
	}

	order := reordered(siblings, path, beside, after)

	if slices.Equal(order, siblings) {
		return nil
	}

	return vault.update(func(data *Data) {
		data.Arranged = slices.DeleteFunc(data.Arranged, func(folder string) bool { return FolderParent(folder) == parent })
		data.Arranged = append(data.Arranged, order...)
	})
}

func reordered(listed []string, moved, beside string, after bool) []string {
	order := slices.DeleteFunc(slices.Clone(listed), func(entry string) bool { return entry == moved })
	at := slices.Index(order, beside)

	if after {
		at++
	}

	return slices.Insert(order, at, moved)
}

func (vault *Vault) PlaceHost(id, beside string, after bool) error {
	_, known := vault.Host(id)
	neighbour, found := vault.Host(beside)

	if !known || !found || id == beside {
		return nil
	}

	folder := CleanFolder(neighbour.Group)

	placed, err := vault.moveHost(id, folder)

	if err != nil {
		return err
	}

	id = placed.ID

	var listed []Host

	for _, saved := range vault.Snapshot().Hosts {
		if CleanFolder(saved.Group) == folder {
			listed = append(listed, saved)
		}
	}

	SortHosts(listed)
	before := hostIDs(listed)
	order := reordered(before, id, beside, after)

	if slices.Equal(order, before) {
		return nil
	}

	return vault.update(func(data *Data) {
		for index := range data.Hosts {
			saved := &data.Hosts[index]

			if place := slices.Index(order, saved.ID); place >= 0 {
				saved.Position = place + 1
			}
		}
	})
}

func hostIDs(hosts []Host) []string {
	ids := make([]string, len(hosts))

	for index, host := range hosts {
		ids[index] = host.ID
	}

	return ids
}
