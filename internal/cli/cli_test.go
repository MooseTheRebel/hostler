package cli

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNewMissingBinary(t *testing.T) {
	_, err := New("hostler-no-such-binary")
	if err == nil || !strings.Contains(err.Error(), "not found on PATH") {
		t.Fatalf("got %v", err)
	}
}

func TestRunCapturesOutputAndExitCode(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Run(context.Background(), "-c", "echo out; echo err >&2; exit 3")
	if err != nil {
		t.Fatal(err)
	}
	want := Result{Stdout: "out\n", Stderr: "err\n", ExitCode: 3}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestRunTimeout(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = r.Run(ctx, "-c", "sleep 5")
	if err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func TestSudoForcedOn(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "1")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"sudo", "-n"}; !reflect.DeepEqual(r.Prefix, want) {
		t.Fatalf("got %v", r.Prefix)
	}
}

func TestSudoForcedOff(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Prefix) != 0 {
		t.Fatalf("got %v", r.Prefix)
	}
}

func TestNewProbeFailureIsNotFatal(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "")
	if _, err := New("sh", "-c", "exit 1"); err != nil {
		t.Fatal(err)
	}
}

func TestRunTimeoutKillsGrandchildren(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = r.Run(ctx, "-c", "sleep 5; true")
	if err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func TestRunInputPassesStdin(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.RunInput(context.Background(), "line one\nline two\n", "-c", "cat; echo done >&2")
	if err != nil {
		t.Fatal(err)
	}
	want := Result{Stdout: "line one\nline two\n", Stderr: "done\n"}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestRunWithoutInputGetsEmptyStdin(t *testing.T) {
	t.Setenv("HOSTLER_SUDO", "0")
	r, err := New("sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := r.Run(ctx, "-c", "cat; echo end")
	if err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "end\n" {
		t.Fatalf("got %+v", got)
	}
}
