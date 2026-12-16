package helpers

import (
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

// RunToolInDir is RunTool with dir as the tool's working directory, for tools
// that write files there.
func RunToolInDir(dir, name string, args ...string) ([]byte, error) {
	return runToolIn(true, dir, name, args...)
}

func runTool(withStderr bool, name string, args ...string) ([]byte, error) {
	return runToolIn(withStderr, "", name, args...)
}

func runToolIn(withStderr bool, dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ToolTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, name, args...)
	command.Dir = dir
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
