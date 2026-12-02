package observability

import (
	"context"
	"log/slog"

	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

// redactingHandler sanitizes messages and structured values before they reach
// any configured logging sink.
type redactingHandler struct {
	inner    slog.Handler
	redactor security.LogRedactor
}

func newRedactingHandler(inner slog.Handler) slog.Handler {
	return &redactingHandler{inner: inner, redactor: security.LogRedactor{}}
}

func (h *redactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *redactingHandler) Handle(ctx context.Context, record slog.Record) error {
	clean := slog.NewRecord(record.Time, record.Level, h.redactor.Redact(record.Message), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		clean.AddAttrs(h.cleanAttr(attr))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func (h *redactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		clean = append(clean, h.cleanAttr(attr))
	}
	return &redactingHandler{inner: h.inner.WithAttrs(clean), redactor: h.redactor}
}

func (h *redactingHandler) WithGroup(name string) slog.Handler {
	return &redactingHandler{inner: h.inner.WithGroup(h.redactor.Redact(name)), redactor: h.redactor}
}

func (h *redactingHandler) cleanAttr(attr slog.Attr) slog.Attr {
	attr.Key = h.redactor.Redact(attr.Key)
	value := attr.Value.Resolve()
	switch value.Kind() {
	case slog.KindString:
		attr.Value = slog.StringValue(h.redactor.Redact(value.String()))
	case slog.KindGroup:
		group := value.Group()
		for index := range group {
			group[index] = h.cleanAttr(group[index])
		}
		attr.Value = slog.GroupValue(group...)
	case slog.KindAny:
		if err, ok := value.Any().(error); ok {
			attr.Value = slog.StringValue(h.redactor.Redact(err.Error()))
		} else {
			attr.Value = slog.StringValue("[REDACTED]")
		}
	}
	return attr
}
