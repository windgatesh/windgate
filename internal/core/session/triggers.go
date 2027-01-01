package session

import (
	"regexp"
	"sync"

	"github.com/windgatesh/vt/parser"
)

const maxTriggerLine = 4096

var alternateScreens = map[int]struct{}{47: {}, 1047: {}, 1049: {}}

type Rule struct {
	ID string
	Re *regexp.Regexp
}

type hit struct {
	rule Rule
	line string
}

type lineMatcher struct {
	mu       sync.Mutex
	rules    []Rule
	on       func(Rule, string)
	parser   *parser.Parser
	line     []rune
	cr       bool
	wasTyped bool
	fired    map[string]struct{}
	hits     []hit
	lines    []string
	onLine   func(string)
	fullView bool
}

func (session *Session) SetTriggers(rules []Rule, on func(Rule, string)) {
	session.matcher.set(rules, on)
}

func (matcher *lineMatcher) set(rules []Rule, on func(Rule, string)) {
	matcher.mu.Lock()
	defer matcher.mu.Unlock()

	matcher.rules, matcher.on = rules, on
	matcher.prepare()
}

func (session *Session) SetLines(on func(string)) {
	session.matcher.listen(on)
}

func (matcher *lineMatcher) listen(on func(string)) {
	matcher.mu.Lock()
	defer matcher.mu.Unlock()

	matcher.onLine = on
	matcher.prepare()
}

func (matcher *lineMatcher) prepare() {
	if matcher.parser == nil {
		matcher.parser = parser.New(matcher)
		matcher.fired = map[string]struct{}{}
	}
}

func (matcher *lineMatcher) typed() {
	matcher.mu.Lock()
	defer matcher.mu.Unlock()

	matcher.wasTyped = true
}

func (matcher *lineMatcher) feed(data []byte) {
	matcher.mu.Lock()

	if len(matcher.rules) == 0 && matcher.onLine == nil {
		matcher.mu.Unlock()
		return
	}

	matcher.parser.Feed(data)
	matcher.check()
	hits, on := matcher.hits, matcher.on
	lines, onLine := matcher.lines, matcher.onLine
	matcher.hits, matcher.lines = nil, nil
	matcher.mu.Unlock()

	for _, hit := range hits {
		on(hit.rule, hit.line)
	}

	for _, line := range lines {
		onLine(line)
	}
}

func (matcher *lineMatcher) check() {
	if matcher.wasTyped || len(matcher.line) == 0 {
		return
	}

	line := string(matcher.line)

	for _, rule := range matcher.rules {
		if _, ok := matcher.fired[rule.ID]; ok || !rule.Re.MatchString(line) {
			continue
		}

		matcher.fired[rule.ID] = struct{}{}
		matcher.hits = append(matcher.hits, hit{rule: rule, line: line})
	}
}

func (matcher *lineMatcher) finish() {
	matcher.check()

	if matcher.onLine != nil && !matcher.fullView && len(matcher.line) > 0 {
		matcher.lines = append(matcher.lines, string(matcher.line))
	}
}

func (matcher *lineMatcher) restart() {
	matcher.line = matcher.line[:0]
	matcher.cr = false
	clear(matcher.fired)
}

func (matcher *lineMatcher) Print(letter rune) {
	if matcher.cr {
		matcher.restart()
	}

	if len(matcher.line) < maxTriggerLine {
		matcher.line = append(matcher.line, letter)
	}
}

func (matcher *lineMatcher) Execute(value byte) {
	switch value {
	case '\n':
		matcher.finish()
		matcher.restart()
		matcher.wasTyped = false
	case '\r':
		matcher.cr = true
	case '\b':
		if count := len(matcher.line); count > 0 && !matcher.cr {
			matcher.line = matcher.line[:count-1]
		}
	case '\t':
		matcher.Print(' ')
	}
}

func (matcher *lineMatcher) CSI(params *parser.Params, inter []byte, final byte) {
	switch final {
	case 'H', 'f':
		if len(inter) == 0 && params.Get(1, 1) == 1 {
			matcher.finish()
			matcher.line = matcher.line[:0]
			matcher.cr = false
		}
	case 'h', 'l':
		if string(inter) != "?" {
			return
		}

		for index := range params.Len() {
			if _, ok := alternateScreens[params.Raw(index)]; ok {
				matcher.fullView = final == 'h'
			}
		}
	}
}

func (matcher *lineMatcher) ESC([]byte, byte) {}

func (matcher *lineMatcher) OSC([]byte) {}
