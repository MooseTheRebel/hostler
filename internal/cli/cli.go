package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	probeTimeout = 10 * time.Second
	waitDelay    = 2 * time.Second
)

type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

type Runner struct {
	Name   string
	Prefix []string
}

func New(name string, probeArgs ...string) (*Runner, error) {
	if _, err := exec.LookPath(name); err != nil {
		return nil, fmt.Errorf("hostler: %s not found on PATH", name)
	}
	r := &Runner{Name: name}
	if useSudo(name, probeArgs) {
		r.Prefix = []string{"sudo", "-n"}
	}
	return r, nil
}

func useSudo(name string, probeArgs []string) bool {
	switch os.Getenv("HOSTLER_SUDO") {
	case "1":
		return true
	case "0":
		return false
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return false
	}
	if _, err := exec.LookPath("sudo"); err != nil {
		return false
	}
	return !probe(append([]string{name}, probeArgs...)) &&
		probe(append([]string{"sudo", "-n", name}, probeArgs...))
}

func probe(argv []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return command(ctx, argv).Run() == nil
}

func command(ctx context.Context, argv []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // running caller-specified CLI argv is this package's purpose
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = waitDelay
	return cmd
}

func (r *Runner) Run(ctx context.Context, args ...string) (Result, error) {
	return r.run(ctx, nil, args)
}

func (r *Runner) RunInput(ctx context.Context, stdin string, args ...string) (Result, error) {
	return r.run(ctx, strings.NewReader(stdin), args)
}

func (r *Runner) run(ctx context.Context, stdin io.Reader, args []string) (Result, error) {
	argv := append(append(append([]string{}, r.Prefix...), r.Name), args...)
	cmd := command(ctx, argv)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		return res, fmt.Errorf("hostler: %s: %w", r.Name, ctxErr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("hostler: %s: %w", r.Name, err)
	}
	return res, nil
}
