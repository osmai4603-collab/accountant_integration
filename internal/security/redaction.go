package security

import (
	"regexp"
	"strings"
)

var (
	bearerPattern = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/-]+=*`)
	secretPattern = regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?token|refresh[_-]?token|token|password|secret)\s*[:=]\s*[^\s,;]+`)
	emailPattern  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	cardPattern   = regexp.MustCompile(`\b(?:\d[ -]?){12,19}\b`)
)

type LogRedactor struct{}

func (LogRedactor) Redact(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = bearerPattern.ReplaceAllString(value, "Bearer [REDACTED]")
	value = secretPattern.ReplaceAllString(value, "$1=[REDACTED]")
	value = emailPattern.ReplaceAllString(value, "[REDACTED_EMAIL]")
	value = cardPattern.ReplaceAllString(value, "[REDACTED_NUMBER]")
	return value
}
