package desktop

import (
	"fmt"
	"slices"
	"strings"
)

const quitNames = 3

func quitMessage(sessions []string, tunnels int) string {
	var parts []string

	if len(sessions) > 0 {
		parts = append(parts, listNames(sessions)+" will disconnect.")
	}

	switch {
	case tunnels == 1:
		parts = append(parts, "1\u00a0tunnel will stop.")
	case tunnels > 1:
		parts = append(parts, fmt.Sprintf("%d\u00a0tunnels will stop.", tunnels))
	}

	return strings.Join(parts, " ")
}

func listNames(names []string) string {
	var unique []string

	for _, name := range names {
		if !slices.Contains(unique, name) {
			unique = append(unique, name)
		}
	}

	if more := len(unique) - quitNames; more > 0 {
		unique = append(unique[:quitNames], fmt.Sprintf("%d more", more))
	}

	last := len(unique) - 1

	if last == 0 {
		return unique[0]
	}

	return strings.Join(unique[:last], ", ") + " and " + unique[last]
}
