package main

import (
	"bytes"
	"golang.org/x/text/encoding/charmap"
	"unicode/utf8"
)

// CP1252 mapping for Go. This is a simplified version.
// In a real-world scenario, you might use a more comprehensive library
// like golang.org/x/text/encoding/charmap
var cp1252ToUTF8 = map[byte][]byte{
	0x80: {0xE2, 0x82, 0xAC}, // €
	0x82: {0xE2, 0x80, 0x9A}, // ‚
	0x83: {0xC6, 0x92},       // ƒ
	0x84: {0xE2, 0x80, 0x9E}, // „
	0x85: {0xE2, 0x80, 0xA6}, // …
	0x86: {0xE2, 0x80, 0xA0}, // †
	0x87: {0xE2, 0x80, 0xA1}, // ‡
	0x88: {0xCB, 0x86},       // ˆ
	0x89: {0xE2, 0x80, 0xB0}, // ‰
	0x8A: {0xC5, 0xA0},       // Š
	0x8B: {0xE2, 0x80, 0xB9}, // ‹
	0x8C: {0xC5, 0x92},       // Œ
	0x8E: {0xC5, 0xBD},       // Ž
	0x91: {0xE2, 0x80, 0x98}, // ‘
	0x92: {0xE2, 0x80, 0x99}, // ’
	0x93: {0xE2, 0x80, 0x9C}, // “
	0x94: {0xE2, 0x80, 0x9D}, // ”
	0x95: {0xE2, 0x80, 0xA2}, // •
	0x96: {0xE2, 0x80, 0x93}, // –
	0x97: {0xE2, 0x80, 0x94}, // —
	0x98: {0xCB, 0x9C},       // ˜
	0x99: {0xE2, 0x84, 0xA2}, // ™
	0x9A: {0xC5, 0xA1},       // š
	0x9B: {0xE2, 0x80, 0xBA}, // ›
	0x9C: {0xC5, 0x93},       // œ
	0x9E: {0xC5, 0xBE},       // ž
	0x9F: {0xC5, 0xB8},       // Ÿ
}

// TidyBytes attempts to convert a string to valid UTF-8, handling common issues
// like CP-1252 characters. This is a simplified port of the Ruby tidy_bytes.
func TidyBytes(s string) string {
	// First, check if the string is already valid UTF-8
	if utf8.ValidString(s) {
		return s
	}

	// Attempt to decode as CP-1252 and then encode to UTF-8
	decoder := charmap.Windows1252.NewDecoder()
	decoded, err := decoder.String(s)
	if err == nil {
		return decoded
	}

	// Fallback: iterate byte by byte and replace known CP-1252 characters
	// and replace invalid UTF-8 sequences with a replacement character.
	var buf bytes.Buffer
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			// Invalid UTF-8 byte, check if it's a known CP-1252 character
			byteVal := s[i]
			if utf8Equivalent, ok := cp1252ToUTF8[byteVal]; ok {
				buf.Write(utf8Equivalent)
			} else {
				// Replace with a generic replacement character if not found in map
				buf.WriteRune('\uFFFD')
			}
			i++
		} else {
			buf.WriteRune(r)
			i += size
		}
	}
	return buf.String()
}
