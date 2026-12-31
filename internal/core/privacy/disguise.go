package privacy

import (
	"strings"
	"unicode/utf8"
)

const decoyDigits = "2846935207"

type Span struct {
	Start, End int
}

func HasIP(text string) bool {
	return RedactIPs(text) != text
}

func Disguise(text string) (string, []Span) {
	var out strings.Builder
	var spans []Span
	written, from := 0, 0

	write := func(piece string) {
		out.WriteString(piece)
		written += utf8.RuneCountInString(piece)
	}

	for from < len(text) {
		area := nextIP(text, from)

		if area == nil {
			break
		}

		write(text[from:area[0]])
		start := written
		write(decoy(text[area[0]:area[1]]))
		spans = append(spans, Span{Start: start, End: written})
		from = area[1]
	}

	write(text[from:])
	return out.String(), spans
}

func decoy(address string) string {
	masked := []byte(address)

	for index, char := range masked {
		if char != '.' && char != ':' {
			masked[index] = decoyDigits[index%len(decoyDigits)]
		}
	}

	return string(masked)
}

func nextIP(text string, from int) []int {
	var found []int

	for _, area := range ipv4.FindAllStringIndex(text, -1) {
		if _, ok := keep[text[area[0]:area[1]]]; !ok && area[0] >= from {
			found = area
			break
		}
	}

	for _, area := range ipv6.FindAllStringIndex(text, -1) {
		if area[0] < from {
			continue
		}

		if found == nil || area[0] < found[0] {
			found = area
		}

		break
	}

	return found
}
