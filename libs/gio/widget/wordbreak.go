package widget

import (
	"strings"
	"unicode"
)

const wordSeparators = "@.:/\\"

type runeKind uint8

const (
	wordRune runeKind = iota
	spaceRune
	separatorRune
)

func (e *textView) kindOf(r rune) runeKind {
	switch {
	case e.Mask != 0:
		return wordRune
	case unicode.IsSpace(r):
		return spaceRune
	case r != 0 && strings.ContainsRune(wordSeparators, r):
		return separatorRune
	}

	return wordRune
}
