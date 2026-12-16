package helpers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"time"
)

// HTTPTimeout limits one HTTP request, from connecting to reading the whole
// response, so a server that stops answering can't hold up a message forever.
const HTTPTimeout = 30 * time.Second

// ToolTimeout limits one run of yt-dlp, gallery-dl, ffmpeg or ffprobe. A tool
// still running after this is stopped and the run fails.
const ToolTimeout = 5 * time.Minute

// toolWaitDelay is how long to wait, after stopping a tool, for programs it
// started itself (such as the ffmpeg that yt-dlp runs to merge video and audio)
// to release its output. Without it, a stopped tool could still block forever.
const toolWaitDelay = 10 * time.Second

// HTTPClient is the HTTP client for every request the bot makes, with
// HTTPTimeout as its time limit.
var HTTPClient = &http.Client{Timeout: HTTPTimeout}

// RunTool runs an external tool and returns what it printed, normal output and
// errors together. It stops the tool after ToolTimeout.
func RunTool(name string, args ...string) ([]byte, error) {
	return runTool(true, name, args...)
}

// RunToolStdout is RunTool, but returns only the tool's normal output, without
// its error messages.
func RunToolStdout(name string, args ...string) ([]byte, error) {
	return runTool(false, name, args...)
}

// RunToolSplit is RunTool, but returns the tool's normal output and its error
// messages separately, for tools that print data to one and logs to the other.
func RunToolSplit(name string, args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ToolTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, name, args...)
	command.WaitDelay = toolWaitDelay
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("%s did not finish within %s and was stopped", name, ToolTimeout)
	}
	return stdout.Bytes(), stderr.Bytes(), err
}

func runTool(withStderr bool, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ToolTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, name, args...)
	command.WaitDelay = toolWaitDelay
	var output []byte
	var err error
	if withStderr {
		output, err = command.CombinedOutput()
	} else {
		output, err = command.Output()
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return output, fmt.Errorf("%s did not finish within %s and was stopped", name, ToolTimeout)
	}
	return output, err
}
