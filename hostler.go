package hostler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/MooseTheRebel/hostler/internal/cli"
)

const (
	BackendLXD       = "lxd"
	BackendMultipass = "multipass"
)

const (
	defaultAttempts         = 4
	defaultTimeoutSeconds   = 120
	probeTimeout            = 10 * time.Second
	launchCommandTimeout    = 15 * time.Minute
	execTimeout             = 10 * time.Minute
	deleteTimeout           = 5 * time.Minute
	ipv4PollInterval        = 5 * time.Second
	defaultCloudInitSeconds = 600
	hostKeyTries            = 10
	hostKeyRetryDelay       = 3 * time.Second
)

var instanceNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

type LaunchOptions struct {
	Backend        string
	Name           string
	Image          string
	CPUs           int
	Memory         string
	Disk           string
	CloudInit      string
	VM             bool
	Attempts       int
	TimeoutSeconds int
}

type Instance struct {
	Backend string
	Name    string
	IPv4    string
}

type ExecResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

type backend interface {
	launchOnce(ctx context.Context, o LaunchOptions) error
	ipv4(ctx context.Context, name string) (string, error)
	exists(ctx context.Context, name string) (bool, error)
	exec(ctx context.Context, name string, argv []string) (cli.Result, error)
	remove(ctx context.Context, name string) error
}

func backendFor(name string) (backend, error) {
	switch name {
	case BackendMultipass:
		return multipassBackend{}, nil
	case BackendLXD:
		return lxdBackend{}, nil
	}
	return nil, fmt.Errorf("hostler: unknown backend %q", name)
}

func probeFor(name string) (string, []string) {
	if name == BackendMultipass {
		return "multipass", []string{"version"}
	}
	return "lxc", []string{"list", "--format", "json"}
}

func Available(backendName string) bool {
	if _, err := backendFor(backendName); err != nil {
		return false
	}
	bin, args := probeFor(backendName)
	r, err := cli.New(bin, args...)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	res, err := r.Run(ctx, args...)
	return err == nil && res.ExitCode == 0
}

func withDefaults(o LaunchOptions) LaunchOptions {
	if o.Name == "" {
		o.Name = RandomName("hostler")
	}
	if o.Image == "" {
		if o.Backend == BackendMultipass {
			o.Image = "lts"
		} else {
			o.Image = "ubuntu:lts"
		}
	}
	if o.Attempts <= 0 {
		o.Attempts = defaultAttempts
	}
	if o.TimeoutSeconds <= 0 {
		o.TimeoutSeconds = defaultTimeoutSeconds
	}
	if o.CloudInit != "" {
		o.CloudInit = normalizeCloudInit(o.CloudInit)
	}
	return o
}

func validateName(backendName, name string) error {
	if len(name) > 63 || !instanceNamePattern.MatchString(name) || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return fmt.Errorf("hostler: %s: invalid instance name %q", backendName, name)
	}
	return nil
}

func validate(o LaunchOptions) error {
	if err := validateName(o.Backend, o.Name); err != nil {
		return err
	}
	if strings.HasPrefix(o.Image, "-") {
		return fmt.Errorf("hostler: %s: launch %s: invalid image %q", o.Backend, o.Name, o.Image)
	}
	return nil
}

func retryWaits(attempts int) []time.Duration {
	waits := []time.Duration{0, 10 * time.Second, 30 * time.Second, 90 * time.Second}
	for len(waits) < attempts {
		waits = append(waits, 90*time.Second)
	}
	return waits[:attempts]
}

func pollIPv4(ctx context.Context, b backend, name string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		ip, err := b.ipv4(ctx, name)
		if err == nil && ip != "" {
			return ip, nil
		}
		if err != nil {
			lastErr = err
		}
		if ctx.Err() != nil || !time.Now().Add(ipv4PollInterval).Before(deadline) {
			if lastErr != nil {
				return "", fmt.Errorf("timed out after %s waiting for IPv4: %w", timeout, lastErr)
			}
			return "", fmt.Errorf("timed out after %s waiting for IPv4", timeout)
		}
		time.Sleep(ipv4PollInterval)
	}
}

func Launch(opts *LaunchOptions) (*Instance, error) {
	if opts == nil {
		return nil, errors.New("hostler: launch options are required")
	}
	b, err := backendFor(opts.Backend)
	if err != nil {
		return nil, err
	}
	o := withDefaults(*opts)
	if err := validate(o); err != nil {
		return nil, err
	}
	existsCtx, existsCancel := context.WithTimeout(context.Background(), probeTimeout)
	found, err := b.exists(existsCtx, o.Name)
	existsCancel()
	if err != nil {
		return nil, err
	}
	if found {
		return nil, fmt.Errorf("hostler: %s: launch %s: instance already exists", o.Backend, o.Name)
	}
	waits := retryWaits(o.Attempts)
	attemptTimeout := launchCommandTimeout + time.Duration(o.TimeoutSeconds)*time.Second
	var lastErr, cleanupErr error
	for attempt := 1; attempt <= o.Attempts; attempt++ {
		time.Sleep(waits[attempt-1])
		ctx, cancel := context.WithTimeout(context.Background(), attemptTimeout)
		err := b.launchOnce(ctx, o)
		if err == nil {
			var ip string
			ip, err = pollIPv4(ctx, b, o.Name, time.Duration(o.TimeoutSeconds)*time.Second)
			if err == nil {
				cancel()
				return &Instance{Backend: o.Backend, Name: o.Name, IPv4: ip}, nil
			}
		}
		lastErr = err
		cancel()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), deleteTimeout)
		cleanupErr = b.remove(cleanupCtx, o.Name)
		cleanupCancel()
	}
	launchErr := fmt.Errorf("hostler: %s: launch %s failed after %d attempts: %w", o.Backend, o.Name, o.Attempts, lastErr)
	if cleanupErr != nil {
		return nil, errors.Join(launchErr, fmt.Errorf("hostler: %s: cleanup of %s failed: %w", o.Backend, o.Name, cleanupErr))
	}
	return nil, launchErr
}

func Get(backendName, name string) (*Instance, error) {
	b, err := backendFor(backendName)
	if err != nil {
		return nil, err
	}
	if err := validateName(backendName, name); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	found, err := b.exists(ctx, name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("hostler: %s: instance %s not found", backendName, name)
	}
	ip, err := b.ipv4(ctx, name)
	if err != nil {
		return nil, err
	}
	return &Instance{Backend: backendName, Name: name, IPv4: ip}, nil
}

func (i *Instance) Exec(argv []string) (ExecResult, error) {
	return i.execWithin(argv, execTimeout)
}

func (i *Instance) execWithin(argv []string, timeout time.Duration) (ExecResult, error) {
	b, err := backendFor(i.Backend)
	if err != nil {
		return ExecResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	res, err := b.exec(ctx, i.Name, argv)
	return ExecResult{Stdout: res.Stdout, Stderr: res.Stderr, ExitCode: res.ExitCode}, err
}

func (i *Instance) WaitForCloudInit(timeoutSeconds int) error {
	if timeoutSeconds <= 0 {
		timeoutSeconds = defaultCloudInitSeconds
	}
	b, err := backendFor(i.Backend)
	if err != nil {
		return err
	}
	existsCtx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	found, err := b.exists(existsCtx, i.Name)
	cancel()
	if err != nil {
		return fmt.Errorf("hostler: %s: cloud-init wait on %s: %w", i.Backend, i.Name, err)
	}
	if !found {
		return fmt.Errorf("hostler: %s: cloud-init wait on %s: instance not found", i.Backend, i.Name)
	}
	res, err := i.execWithin([]string{"cloud-init", "status", "--wait"}, time.Duration(timeoutSeconds)*time.Second)
	if err != nil {
		return fmt.Errorf("hostler: %s: cloud-init wait on %s: %w", i.Backend, i.Name, err)
	}
	if !strings.Contains(res.Stdout, "status:") {
		return fmt.Errorf("hostler: %s: cloud-init status on %s exited %d without status output: %s", i.Backend, i.Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	switch res.ExitCode {
	case 0, 2:
		return nil
	case 1:
		log.Printf("hostler: %s: cloud-init on %s reported errors: %s", i.Backend, i.Name, strings.TrimSpace(res.Stdout+res.Stderr))
		return nil
	}
	return fmt.Errorf("hostler: %s: cloud-init status on %s exited %d: %s", i.Backend, i.Name, res.ExitCode, strings.TrimSpace(res.Stderr))
}

func (i *Instance) HostKey(keyType string) (string, error) {
	switch keyType {
	case "ed25519", "ecdsa", "rsa":
	default:
		return "", fmt.Errorf("hostler: %s: host key %s: unsupported host key type %q", i.Backend, i.Name, keyType)
	}
	var lastErr error
	for try := 0; try < hostKeyTries; try++ {
		if try > 0 {
			time.Sleep(hostKeyRetryDelay)
		}
		res, err := i.Exec([]string{"cat", "/etc/ssh/ssh_host_" + keyType + "_key.pub"})
		if err != nil {
			lastErr = err
			continue
		}
		fields := strings.Fields(res.Stdout)
		if res.ExitCode == 0 && len(fields) >= 2 {
			return fields[0] + " " + fields[1], nil
		}
		lastErr = fmt.Errorf("exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return "", fmt.Errorf("hostler: %s: read %s host key on %s: %w", i.Backend, keyType, i.Name, lastErr)
}

func (i *Instance) KnownHostsLine(keyType string) (string, error) {
	if i.IPv4 == "" {
		return "", fmt.Errorf("hostler: %s: known hosts line for %s: instance has no IPv4 address", i.Backend, i.Name)
	}
	key, err := i.HostKey(keyType)
	if err != nil {
		return "", err
	}
	return i.IPv4 + " " + key, nil
}

func (i *Instance) Delete() error {
	b, err := backendFor(i.Backend)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), deleteTimeout)
	defer cancel()
	return b.remove(ctx, i.Name)
}
