package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := map[string]struct {
		source string
		want   []Block
	}{
		"heading and styles": {
			"# Title\n\nSome **bold**, *soft* and `co de`\nnext &amp; line.",
			[]Block{
				{Kind: Heading, Level: 1, Spans: []Span{{Text: "Title"}}},
				{Spans: []Span{{Text: "Some "}, {Text: "bold", Bold: true}, {Text: ", "}, {Text: "soft", Italic: true}, {Text: " and "}, {Text: "co de", Code: true}, {Text: " next & line."}}},
			},
		},
		"nested list": {
			"3. one\n   - two\n4. three",
			[]Block{
				{Depth: 1, Marker: "3.", Tight: true, Spans: []Span{{Text: "one"}}},
				{Depth: 2, Marker: bullet, Tight: true, Spans: []Span{{Text: "two"}}},
				{Depth: 1, Marker: "4.", Tight: true, Spans: []Span{{Text: "three"}}},
			},
		},
		"code": {
			"```lua\nlocal a = 1\n\nb()\n```",
			[]Block{{Kind: Code, Text: "local a = 1\n\nb()"}},
		},
		"only web links": {
			"[site](https://example.com) [file](file:///etc/passwd) [script](javascript:alert) [near](docs/a.md)",
			[]Block{{Spans: []Span{{Text: "site", Link: "https://example.com"}, {Text: " file script near"}}}},
		},
		"html is left out": {
			"<script>alert(1)</script>\n\nHi <b>there</b>",
			[]Block{{Spans: []Span{{Text: "Hi there"}}}},
		},
		"table": {
			"| A | B |\n|---|---|\n| 1 | 2 |",
			[]Block{{Kind: Table, Rows: [][][]Span{{{{Text: "A"}}, {{Text: "B"}}}, {{{Text: "1"}}, {{Text: "2"}}}}}},
		},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if got := Parse(test.source); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("# a\n- b\n  > c\n\n| a |\n|---|\n| `b` |")
	f.Add(strings.Repeat("> ", 200) + "deep")
	f.Add(strings.Repeat("*a ", 50) + strings.Repeat("b* ", 50))

	f.Fuzz(func(t *testing.T, source string) {
		for _, block := range Parse(source) {
			for _, span := range block.Spans {
				if span.Link != "" && !strings.HasPrefix(strings.ToLower(span.Link), "http") {
					t.Fatalf("got the link %q", span.Link)
				}
			}
		}
	})
}
