package gateway

import (
	"context"
	"testing"
)

func TestOpenRuntimeRequiresDSN(t *testing.T) {
	for _, dsn := range []string{"", "   ", "\t\n"} {
		runtime, err := OpenRuntime(context.Background(), dsn)
		if err == nil {
			t.Fatalf("OpenRuntime(%q) returned no error", dsn)
		}
		if runtime != nil {
			t.Fatalf("OpenRuntime(%q) returned a runtime on failure", dsn)
		}
	}
}

func TestNewRuntimeRequiresDSN(t *testing.T) {
	if _, err := NewRuntime(context.Background(), " "); err == nil {
		t.Fatal("NewRuntime returned no error for an empty DSN")
	}
}

func TestRuntimeCloseIsNilSafe(t *testing.T) {
	var runtime *Runtime
	if err := runtime.Close(context.Background()); err != nil {
		t.Fatalf("nil runtime Close: %v", err)
	}
	if err := (&Runtime{}).Close(nil); err != nil {
		t.Fatalf("empty runtime Close: %v", err)
	}
}
