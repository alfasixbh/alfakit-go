package alfakit

import (
	"strings"
	"unicode"
)

// runeWidth is `mb_strwidth()` of one character: East Asian wide and fullwidth characters
// count 2.
func runeWidth(r rune) int {
	for _, span := range wideRanges {
		if r >= span[0] && r <= span[1] {
			return 2
		}
	}
	return 1
}

var wideRanges = [][2]rune{
	{0x1100, 0x115F}, {0x231A, 0x231B}, {0x2329, 0x232A}, {0x23E9, 0x23EC}, {0x23F0, 0x23F0}, {0x23F3, 0x23F3}, {0x25FD, 0x25FE}, {0x2614, 0x2615},
	{0x2648, 0x2653}, {0x267F, 0x267F}, {0x2693, 0x2693}, {0x26A1, 0x26A1}, {0x26AA, 0x26AB}, {0x26BD, 0x26BE}, {0x26C4, 0x26C5}, {0x26CE, 0x26CE},
	{0x26D4, 0x26D4}, {0x26EA, 0x26EA}, {0x26F2, 0x26F3}, {0x26F5, 0x26F5}, {0x26FA, 0x26FA}, {0x26FD, 0x26FD}, {0x2705, 0x2705}, {0x270A, 0x270B},
	{0x2728, 0x2728}, {0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755}, {0x2757, 0x2757}, {0x2795, 0x2797}, {0x27B0, 0x27B0}, {0x27BF, 0x27BF},
	{0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B55}, {0x2E80, 0x303E}, {0x3041, 0x33FF}, {0x3400, 0x4DBF}, {0x4E00, 0x9FFF}, {0xA000, 0xA4CF},
	{0xAC00, 0xD7A3}, {0xF900, 0xFAFF}, {0xFE30, 0xFE4F}, {0xFF00, 0xFF60}, {0xFFE0, 0xFFE6}, {0x1F300, 0x1F64F}, {0x1F900, 0x1F9FF}, {0x20000, 0x3FFFD},
}

// LimitText is `Str::limit()`: text wider than limit (display width) is cut and end added.
func LimitText(text string, limit int, end string) string {
	width := 0
	for _, r := range text {
		width += runeWidth(r)
	}
	if width <= limit {
		return text
	}
	var cut strings.Builder
	width = 0
	for _, r := range text {
		width += runeWidth(r)
		if width > limit {
			break
		}
		cut.WriteRune(r)
	}
	return strings.TrimRightFunc(cut.String(), unicode.IsSpace) + end
}

// LimitWords is `Str::words()`: the first words and end when there were more.
func LimitWords(text string, words int, end string) string {
	if words <= 0 {
		return text
	}
	count, inWord := 0, false
	start := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
	for index, r := range text[start:] {
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			inWord = true
			count++
			if count > words {
				return strings.TrimRightFunc(text[:start+index], unicode.IsSpace) + end
			}
		}
	}
	return text
}
