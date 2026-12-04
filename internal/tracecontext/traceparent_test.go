package tracecontext

import (
	"context"
	"testing"
)

func TestValidW3CTraceparent(t *testing.T) {
	for _, value := range []string{
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00",
	} {
		if !Valid(value) {
			t.Errorf("Valid(%q) = false", value)
		}
	}
	for _, value := range []string{
		"",
		"not-a-traceparent",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",
		"ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01",
	} {
		if Valid(value) {
			t.Errorf("Valid(%q) = true", value)
		}
	}
}

func TestTraceparentContextIgnoresInvalidValues(t *testing.T) {
	ctx := WithTraceparent(context.Background(), "invalid")
	if got := FromContext(ctx); got != "" {
		t.Fatalf("FromContext() = %q, want empty", got)
	}
	valid := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	if got := FromContext(WithTraceparent(ctx, valid)); got != valid {
		t.Fatalf("FromContext() = %q, want %q", got, valid)
	}
}
