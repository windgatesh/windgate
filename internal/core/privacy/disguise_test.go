package privacy

import (
	"strings"
	"testing"
)

func TestDisguiseMarksWhereEachAddressWas(t *testing.T) {
	cases := map[string]string{
		"no address":  "web server",
		"one":         "root@10.20.30.40:2222",
		"after runes": "café “10.20.30.40” (copy)",
		"two kinds":   "2001:db8:1:2:3:4:5:6 and 10.20.30.40",
		"kept":        "127.0.0.1 to 10.20.30.40",
	}

	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			shown, spans := Disguise(text)
			runes := []rune(shown)
			var rest strings.Builder
			from := 0

			for _, span := range spans {
				if got := string(runes[span.Start:span.End]); strings.Contains(text, got) {
					t.Fatalf("got the real address %q marked, want a decoy", got)
				}

				rest.WriteString(string(runes[from:span.Start]) + "|")
				from = span.End
			}

			rest.WriteString(string(runes[from:]))
			want := ipv4.ReplaceAllStringFunc(ipv6.ReplaceAllString(text, "|"), func(ip string) string {
				if _, ok := keep[ip]; ok {
					return ip
				}

				return "|"
			})

			if rest.String() != want {
				t.Fatalf("got %q around the addresses, want %q", rest.String(), want)
			}
		})
	}
}
