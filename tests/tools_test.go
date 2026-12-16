package tests

import (
	"errors"
	"strings"
	"testing"
	"time"

	"lilfella/helpers"
)

func TestRunToolSplitStopsOnText(t *testing.T) {
	start := time.Now()
	stdout, stderr, err := helpers.RunToolSplit("rate limit", "sh", "-c", `echo data; echo "API rate limit exceeded" >&2; sleep 30`)
	if !errors.Is(err, helpers.ErrToolStopOutput) {
		t.Fatalf("RunToolSplit() error = %v, want ErrToolStopOutput", err)
	}
	if time.Since(start) > 15*time.Second {
		t.Errorf("RunToolSplit() took %s; the tool was not stopped", time.Since(start))
	}
	if strings.TrimSpace(string(stdout)) != "data" || !strings.Contains(string(stderr), "rate limit") {
		t.Errorf("RunToolSplit() stdout = %q, stderr = %q", stdout, stderr)
	}
}

func TestRunToolSplitKeepsStreamsApart(t *testing.T) {
	stdout, stderr, err := helpers.RunToolSplit("rate limit", "sh", "-c", `echo '[1]'; echo log >&2`)
	if err != nil || strings.TrimSpace(string(stdout)) != "[1]" || strings.TrimSpace(string(stderr)) != "log" {
		t.Fatalf("RunToolSplit() = %q, %q, %v", stdout, stderr, err)
	}
}
