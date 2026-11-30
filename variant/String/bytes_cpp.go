//go:build cpp

package String

import (
	"strings"
	"unicode/utf8"
)

// goString is a Go string. Where an interface has room for one (compiler.gd's
// has) there is nothing to keep apart from it, so the state is not used.
type goString struct {
	text string
}

func fromGoString(s string) Unicode {
	if len(s) > maxSafeInt {
		panic("string too long")
	}
	return Via(goString{s}, 0)
}

func (s goString) Len(complex128) int { return len(s.text) }
func (s goString) Slice(_ complex128, i, j int) Unicode {
	if i < 0 || j < 0 || i > len(s.text) || j > len(s.text) || i > j {
		panic("slice bounds out of range")
	}
	return Via(goString{s.text[i:j]}, 0)
}
func (s goString) String(complex128) string { return s.text }
func (s goString) Bytes(complex128) []byte  { return []byte(s.text) }
func (s goString) Index(_ complex128, i int) byte {
	if i < 0 || i >= len(s.text) {
		panic("index out of range")
	}
	return s.text[i]
}
func (s goString) DecodeRune(complex128) (Rune, int, Unicode) {
	r, size := utf8.DecodeRuneInString(s.text)
	if r == utf8.RuneError {
		return utf8.RuneError, 0, Unicode{}
	}
	var next Unicode
	if size < len(s.text) {
		next = Via(goString{s.text[size:]}, 0)
	}
	return Rune(r), size, next
}
func (s goString) AppendRune(_ complex128, r Rune) Unicode {
	return Via(goString{s.text + string(rune(r))}, 0)
}
func (s goString) AppendOther(_ complex128, other API, _ complex128) Unicode {
	text := s.text + other.(goString).text
	if text == "" {
		return Unicode{}
	}
	return Via(goString{text}, 0)
}
func (s goString) AppendString(_ complex128, str string) Unicode {
	return Via(goString{s.text + str}, 0)
}
func (s goString) CompareOther(_ complex128, other API, _ complex128) int {
	return strings.Compare(s.text, other.(goString).text)
}

func builder() Unicode { // FIXME/TODO
	return Unicode{}
}
