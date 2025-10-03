package main

import (
	"regexp"
	"strings"
)

// ToRegex converts a string to a regular expression.
// It attempts to mimic the Ruby `to_regex` functionality, especially for literal and detected regexes.
func ToRegex(pattern string) (*regexp.Regexp, error) {
	// In Ruby, if no options are given, and it's not a detected regex, it returns nil.
	// In Go, we'll return an error or a nil regexp if it's not a valid regex pattern.

	// Check if the pattern is already a regex literal (e.g., /pattern/i)
	if strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		// Extract the pattern and potential flags
		trimmedPattern := strings.TrimPrefix(strings.TrimSuffix(pattern, "/"), "/")
		// Go's regexp doesn't support inline flags like Ruby's /pattern/i
		// We'll just compile the pattern directly for now.
		return regexp.Compile(trimmedPattern)
	}

	// If it's not a regex literal, treat it as a literal string to be escaped
	// and then compiled into a regex.
	return regexp.Compile(regexp.QuoteMeta(pattern))
}
