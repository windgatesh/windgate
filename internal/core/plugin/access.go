package plugin

import "strings"

const networkText = "Exchange data with "

var permissionTexts = map[string]string{
	PermissionRun:       "Run commands on the servers you are connected to",
	PermissionWrite:     "Type in your terminals",
	PermissionRead:      "Read what your terminals print and the text you select",
	PermissionHosts:     "See your saved hosts, without passwords or keys, and connect to them",
	PermissionSessions:  "See the name, address and user of open sessions",
	PermissionClipboard: "Put text in your clipboard",
}

func (access Access) Describe() []string {
	var lines []string

	for _, permission := range Permissions {
		if !access.allows(permission) {
			continue
		}

		if permission == PermissionNetwork {
			lines = append(lines, networkText+strings.Join(access.Network, ", "))
			continue
		}

		lines = append(lines, permissionTexts[permission])
	}

	return lines
}
