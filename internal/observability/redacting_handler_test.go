package observability

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactingHandlerSanitizesMessagesAttributesAndErrors(t *testing.T) {
	var output bytes.Buffer
	handler := newRedactingHandler(slog.NewJSONHandler(&output, nil))
	logger := slog.New(handler)
	logger.Info("request token=body-secret\nforged=true", "authorization", "Bearer abc.def.signature",
		"error", errors.New("failed for person@example.com secret=db-password"), "raw", map[string]any{"payload": "private"})
	text := output.String()
	for _, sensitive := range []string{"body-secret", "abc.def.signature", "person@example.com", "db-password", "private", "\nforged=true"} {
		if strings.Contains(text, sensitive) {
			t.Fatalf("log output contains %q: %s", sensitive, text)
		}
	}
}
