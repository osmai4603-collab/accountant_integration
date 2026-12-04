package tracecontext

import (
	"context"
	"strings"
)

type contextKey struct{}

// Valid reports whether value is a valid W3C Trace Context version 00
// traceparent value.
func Valid(value string) bool {
	if len(value) != 55 || value != strings.ToLower(value) {
		return false
	}
	if value[2] != '-' || value[35] != '-' || value[52] != '-' || value[:2] != "00" {
		return false
	}
	traceID, parentID, flags := value[3:35], value[36:52], value[53:55]
	if traceID == "00000000000000000000000000000000" || parentID == "0000000000000000" {
		return false
	}
	for _, field := range []string{traceID, parentID, flags} {
		for _, character := range field {
			if !(character >= '0' && character <= '9') && !(character >= 'a' && character <= 'f') {
				return false
			}
		}
	}
	return true
}

func WithTraceparent(ctx context.Context, value string) context.Context {
	if !Valid(value) {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, value)
}

func FromContext(ctx context.Context) string {
	value, _ := ctx.Value(contextKey{}).(string)
	if Valid(value) {
		return value
	}
	return ""
}
