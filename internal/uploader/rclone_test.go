package uploader

import (
	"strings"

	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"testing"

	"zee-mirror/internal/config"
	"zee-mirror/internal/domain"
)

// TestMain doubles as the fake "rclone" binary: when ZEE_FAKE_TOOL=1 is set,
// the test binary replays canned stdout/stderr and exits with FAKE_EXIT.
func TestMain(m *testing.M) {
	if os.Getenv("ZEE_FAKE_TOOL") == "1" {
		if out := os.Getenv("FAKE_STDOUT"); out != "" {
			fmt.Fprint(os.Stdout, out)
		}
		if errOut := os.Getenv("FAKE_STDERR"); errOut != "" {
			fmt.Fprint(os.Stderr, errOut)
		}
		code, _ := strconv.Atoi(os.Getenv("FAKE_EXIT"))
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func fakeTool(exit int, stdout, stderr string) func(context.Context, string, ...string) *exec.Cmd {
	return func(_ context.Context, _ string, _ ...string) *exec.Cmd {
		// #nosec G204 G702 -- fixed test-binary invocation, no tainted args
		cmd := exec.Command(os.Args[0], "-fake.tool")
		cmd.Env = append(os.Environ(),
			"ZEE_FAKE_TOOL=1",
			fmt.Sprintf("FAKE_EXIT=%d", exit),
			"FAKE_STDOUT="+stdout,
			"FAKE_STDERR="+stderr,
		)
		return cmd
	}
}

func testUploader(t *testing.T) (*RcloneUploader, *domain.Task) {
	t.Helper()
	cfg := &config.Config{
		ConfigDir:      t.TempDir(),
		RcloneDest:     "gdrive:/MirrorBot",
		RcloneLogLevel: "info",
	}
	local := t.TempDir() + "/movie.mkv"
	if err := os.WriteFile(local, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return NewRcloneUploader(cfg), &domain.Task{
		ID:        "t1",
		FileName:  "movie.mkv",
		LocalPath: local,
	}
}

const statsLine = "Transferred: 750 MiB / 1 GiB, 73%, 50 MiB/s, ETA 5s"

func TestUpload_SuccessWithFakeRclone(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = fakeTool(0, "http://fake.link\n", statsLine)

	r, task := testUploader(t)

	var mu sync.Mutex
	var seen []ProgressUpdate

	err := r.Upload(context.Background(), task, func(p ProgressUpdate) {
		mu.Lock()
		seen = append(seen, p)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if task.RemotePath == "" {
		t.Error("RemotePath not set")
	}

	// rclone.go:720 throttles parsed stats to one update per 2s; fake exits
	// instantly, so only the terminal 100% update must arrive.
	final := false
	mu.Lock()
	for _, p := range seen {
		if p.Progress == 100 && p.TotalSize > 0 {
			final = true
		}
	}
	mu.Unlock()
	if !final {
		t.Fatal("no final 100% progress update")
	}
}

func TestUpload_FakeRcloneFailure(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = fakeTool(1, "", "quota exceeded")

	r, task := testUploader(t)
	err := r.Upload(context.Background(), task, func(ProgressUpdate) {})
	if err == nil {
		t.Fatal("expected error when fake rclone exits 1")
	}
	var ext *domain.ExternalError
	if !errors.As(err, &ext) {
		t.Fatalf("error type %T, want *domain.ExternalError", err)
	}
}

// failoverTool fails for the primary remote and succeeds for any dest
// containing "backup", proving the loop moves to the fallback remote.
func failoverTool() func(context.Context, string, ...string) *exec.Cmd {
	return func(_ context.Context, _ string, args ...string) *exec.Cmd {
		dest := ""
		if len(args) > 2 {
			dest = args[2]
		}
		exit := 1
		stdout := "quota exceeded"
		if strings.Contains(dest, "backup") {
			exit = 0
			stdout = "http://fake.link\n" + statsLine
		}
		cmd := exec.Command(os.Args[0], "-test.run=XXXNoSuchTest") // #nosec G204 G702 // fixed test-binary args
		cmd.Env = append(os.Environ(), "ZEE_FAKE_TOOL=1",
			fmt.Sprintf("FAKE_EXIT=%d", exit), "FAKE_STDOUT="+stdout)
		return cmd
	}
}

func TestUpload_FailoverToFallbackRemote(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = failoverTool()

	r, task := testUploader(t)
	r.cfg.RcloneDestFallbacks = []string{"backup:/MirrorBot"}

	var mu sync.Mutex
	var finalProgress float64
	err := r.Upload(context.Background(), task, func(p ProgressUpdate) {
		mu.Lock()
		finalProgress = p.Progress
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("failover Upload: %v", err)
	}
	if !strings.Contains(task.RemotePath, "backup") {
		t.Errorf("RemotePath = %q, want fallback remote", task.RemotePath)
	}
	mu.Lock()
	if finalProgress != 100 {
		t.Errorf("final progress = %v, want 100", finalProgress)
	}
	mu.Unlock()
}

func TestUpload_FallbackUsesSameSubfolderAsMain(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = failoverTool()

	r, task := testUploader(t)
	r.cfg.RcloneDestFallbacks = []string{"backup:/B"}
	for organize, want := range map[bool]string{false: "backup:/B/movie.mkv", true: "backup:/B/🎥 Videos/movie.mkv"} {
		r.cfg.SmartAutoOrganization = organize
		if err := r.Upload(context.Background(), task, func(ProgressUpdate) {}); err != nil {
			t.Fatal(err)
		}
		if task.RemotePath != want {
			t.Errorf("organize %v: RemotePath = %q, want %q", organize, task.RemotePath, want)
		}
	}
}

func TestUpload_ReportsFailedSecondDestination(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		exit := 0
		if len(args) > 2 && args[2] == "s3:/copy" {
			exit = 1
		}
		return fakeTool(exit, `{"ID":"abc"}`, "")(ctx, name, args...)
	}

	r, task := testUploader(t)
	task.Dest2 = "s3:/copy"
	var shown string
	err := r.Upload(context.Background(), task, func(p ProgressUpdate) {
		if p.Error != "" {
			shown = p.Error
		}
	})
	if err != nil || !strings.Contains(shown, "s3:/copy") {
		t.Fatalf("err = %v, shown = %q", err, shown)
	}
}

func TestCloudLink_NeverSharesTheFile(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		out := map[string]string{"listremotes": "gdrive: drive\none: onedrive\n", "lsjson": `{"ID":"abc","IsDir":false}`}[args[0]]
		if out == "" {
			t.Errorf("unexpected rclone %v", args)
		}
		return fakeTool(0, out, "")(ctx, name, args...)
	}

	r, _ := testUploader(t)
	if got := r.CloudLink(context.Background(), "gdrive:/a.zip"); got != "https://drive.google.com/file/d/abc/view" {
		t.Errorf("drive link = %q", got)
	}
	if got := r.CloudLink(context.Background(), "one:/a.zip"); got != "" {
		t.Errorf("link for other storage = %q, want none", got)
	}
}

func TestUpload_StatsLinesIgnoreLogLevel(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	var uploadArgs []string
	run := fakeTool(0, "http://fake.link\n", statsLine)
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if args[0] == "copy" {
			uploadArgs = args
		}
		return run(ctx, name, args...)
	}

	r, task := testUploader(t)
	if err := r.Upload(context.Background(), task, func(ProgressUpdate) {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(uploadArgs, " "), "--stats-log-level ERROR") {
		t.Fatalf("stats would be hidden and the watchdog would kill the upload: %v", uploadArgs)
	}
}

func TestUpload_Destination(t *testing.T) {
	old := execCommand
	t.Cleanup(func() { execCommand = old })
	execCommand = fakeTool(0, "http://fake.link\n", statsLine)

	r, task := testUploader(t)
	upload := func(want string) {
		t.Helper()
		if err := r.Upload(context.Background(), task, func(ProgressUpdate) {}); err != nil {
			t.Fatal(err)
		}
		if task.RemotePath != want {
			t.Errorf("RemotePath = %q, want %q", task.RemotePath, want)
		}
	}
	upload("gdrive:/MirrorBot/movie.mkv")
	r.cfg.SetDest("s3:/New")
	upload("s3:/New/movie.mkv")
	task.Dest = "gdrive:/Chosen"
	upload("gdrive:/Chosen/movie.mkv")
}
