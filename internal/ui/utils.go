package ui

import "strings"

func truncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ") // Normalize newlines for single-line preview
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}
