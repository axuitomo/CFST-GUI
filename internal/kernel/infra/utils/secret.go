package utils

import "strings"

// IsMaskedSecret reports whether value is blank or a masked credential placeholder
// such as "ab...cd", "ab***cd", or "******".
func IsMaskedSecret(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "...") || strings.Contains(value, "***") || strings.Trim(value, "*") == ""
}
