package main

import (
	"bufio"
	"context"
	"errors"
	"github.com/d-Rickyy-b/certstream-server-go/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/d-Rickyy-b/certstream-server-go/internal/certstream"
)

func TestBudgetAndSupervisorCompletion(t *testing.T) {
	if certstream.CooperativeShutdown != 25*time.Second || certstream.GlobalShutdown != 30*time.Second {
		t.Fatal("production budget changed")
	}
	sentinel := errors.New("consumer error concurrent with signal")
	signals := make(chan os.Signal, 2)
	signals <- syscall.SIGTERM
	forceCalled := false
	err := supervise(context.Background(), signals, make(chan time.Time, 1), time.Second, func(ctx context.Context) error { <-ctx.Done(); return sentinel }, func(int) { forceCalled = true })
	if !errors.Is(err, sentinel) || forceCalled {
		t.Fatal("real error suppressed", err)
	}
}

// TestProcessHelper is intentionally a subprocess: Go cannot kill an uncooperative goroutine.
func TestProcessHelper(t *testing.T) {
	mode := os.Getenv("CERTPHISH_LIFECYCLE_HELPER")
	if mode == "" {
		return
	}
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	os.Stdout.Write([]byte("R\n"))
	budget := 100 * time.Millisecond
	if mode == "second" || mode == "graceful" {
		budget = 5 * time.Second
	}
	result := supervise(context.Background(), signals, make(chan time.Time, 1), budget, func(ctx context.Context) error {
		if mode == "graceful" {
			cfg := config.Config{}
			cfg.General.DisableDefaultLogs = true
			cfg.General.AdditionalLogs = []config.LogConfig{{URL: os.Getenv("CERTPHISH_LIFECYCLE_FIXTURE"), Operator: "fixture"}}
			return runDevelopment(ctx, cfg, io.Discard)
		}
		<-ctx.Done()
		os.Stdout.Write([]byte("S\n"))
		// Models a callback, filesystem call or diagnostic writer that never returns.
		select {}
	}, os.Exit)
	if mode == "graceful" && result == nil {
		os.Exit(0)
	}
	os.Exit(9)
}
func TestExecutableForcedShutdown(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX signal delivery fixture")
	}
	for _, mode := range []string{"deadline", "second"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProcessHelper$")
			cmd.Env = append(os.Environ(), "CERTPHISH_LIFECYCLE_HELPER="+mode)
			output, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			scanner := bufio.NewScanner(output)
			if !scanner.Scan() || scanner.Text() != "R" {
				t.Fatal("child not ready")
			}
			start := time.Now()
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			if !scanner.Scan() || scanner.Text() != "S" {
				t.Fatal("child did not begin stop")
			}
			if mode == "second" {
				if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
					t.Fatal(err)
				}
			}
			err = cmd.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || ctx.Err() != nil || time.Since(start) > 2*time.Second {
				t.Fatalf("forced stop failed: %v", err)
			}
		})
	}
}

func TestExecutableGracefulSignalExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX signal fixture")
	}
	entered := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done() }))
	defer fixture.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProcessHelper$")
	cmd.Env = append(os.Environ(), "CERTPHISH_LIFECYCLE_HELPER=graceful", "CERTPHISH_LIFECYCLE_FIXTURE="+fixture.URL)
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() || scanner.Text() != "R" {
		t.Fatal("child not ready")
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("child not acquiring")
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("requested clean stop did not exit zero: %v", err)
	}
}
