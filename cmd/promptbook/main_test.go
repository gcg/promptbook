package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	for _, arg := range []string{"--version", "-v"} {
		t.Run(arg, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := run([]string{arg}, &out, &errBuf)
			if code != 0 {
				t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
			}
			if !strings.Contains(out.String(), "promptbook") {
				t.Fatalf("expected version output to mention promptbook, got %q", out.String())
			}
		})
	}
}

func TestRunUsage(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run(nil, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("expected usage output, got %q", out.String())
	}
}
