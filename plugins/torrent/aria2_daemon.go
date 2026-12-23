package torrent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"zee-mirror/pkg/netguard"
)

type Aria2Daemon struct {
	stop          chan struct{}
	stopped       chan struct{}
	Secret        string
	maxConcurrent int
	stopOnce      sync.Once
}

var aria2RestartDelay = 2 * time.Second

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func NewAria2Daemon(secret string, maxConcurrent int) *Aria2Daemon {
	return &Aria2Daemon{Secret: secret, maxConcurrent: maxConcurrent, stop: make(chan struct{})}
}

// Start runs aria2 until Stop, and starts it again if it dies.
func (d *Aria2Daemon) Start() error {
	slog.Info("Starting aria2c daemon...")
	cmd, err := d.launch()
	if err != nil {
		return err
	}
	d.stopped = make(chan struct{})
	go d.supervise(cmd)

	time.Sleep(2 * time.Second)
	slog.Info("aria2c daemon started successfully")
	return nil
}

func (d *Aria2Daemon) supervise(cmd *exec.Cmd) {
	defer close(d.stopped)
	for {
		exited := make(chan error, 1)
		if cmd != nil {
			go func() { exited <- cmd.Wait() }()
		} else {
			exited <- fmt.Errorf("could not start")
		}

		select {
		case <-d.stop:
			if cmd != nil {
				terminate(cmd, exited)
			}
			return
		case err := <-exited:
			slog.Error("aria2c stopped, starting it again", "error", err)
		}

		select {
		case <-d.stop:
			return
		case <-time.After(aria2RestartDelay):
		}
		var err error
		if cmd, err = d.launch(); err != nil {
			slog.Error("Failed to restart aria2c", "error", err)
			cmd = nil
		}
	}
}

func (d *Aria2Daemon) launch() (*exec.Cmd, error) {
	args := []string{
		"--enable-rpc",
		"--rpc-listen-all=false",
		"--rpc-listen-port=6800",
		fmt.Sprintf("--max-concurrent-downloads=%d", d.maxConcurrent),
		"--rpc-secret=" + d.Secret,
		"--all-proxy=" + netguard.ProxyURL(),
		// ftp and BitTorrent trackers only work through a tunnel.
		"--proxy-method=tunnel",
	}

	// #nosec G702 -- args are internal constants plus the RPC secret; no user input, no shell
	cmd := exec.CommandContext(context.Background(), "aria2c", args...)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to get aria2c stdout pipe: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to get aria2c stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start aria2c: %w", err)
	}

	go streamAria2Output(stdoutPipe, false)
	go streamAria2Output(stderrPipe, true)
	return cmd, nil
}

func (d *Aria2Daemon) Stop() {
	d.stopOnce.Do(func() { close(d.stop) })
	if d.stopped != nil {
		<-d.stopped
	}
}

func terminate(cmd *exec.Cmd, exited <-chan error) {
	slog.Info("Stopping aria2c daemon...")
	// SIGTERM lets aria2 save its .aria2 control files; after a kill, downloads restart from the last autosave.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case err := <-exited:
		slog.Info("aria2c stopped", "error", err)
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		slog.Warn("aria2c had to be killed", "error", <-exited)
	}
}

func streamAria2Output(r io.Reader, isErr bool) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		line = ansiEscapePattern.ReplaceAllString(line, "")

		if isErr || strings.Contains(line, "[WARN]") {
			slog.Warn("aria2c", "output", line)
			continue
		}

		if strings.HasPrefix(line, "[#") ||
			strings.HasPrefix(line, "*** Download Progress Summary") ||
			strings.HasPrefix(line, "===") ||
			strings.HasPrefix(line, "---") ||
			strings.HasPrefix(line, "FILE:") {
			continue
		}

		slog.Info("aria2c", "output", line)
	}
	if err := scanner.Err(); err != nil {
		slog.Warn("aria2c output stream error", "error", err)
	}
}
