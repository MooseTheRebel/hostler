package hostler

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/MooseTheRebel/hostler/internal/cli"
)

const multipassMinLaunchTimeoutSeconds = 300

type multipassBackend struct{}

func multipassRunner(op string) (*cli.Runner, error) {
	r, err := cli.New("multipass", "version")
	if err != nil {
		return nil, fmt.Errorf("hostler: multipass: %s: %w", op, err)
	}
	return r, nil
}

func (multipassBackend) launchOnce(ctx context.Context, o LaunchOptions) error {
	r, err := multipassRunner("launch " + o.Name)
	if err != nil {
		return err
	}
	res, err := r.RunInput(ctx, o.CloudInit, multipassLaunchArgs(o)...)
	if err != nil {
		return fmt.Errorf("hostler: multipass: launch %s: %w", o.Name, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("hostler: multipass: launch %s: exit %d: %s", o.Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func multipassLaunchArgs(o LaunchOptions) []string {
	timeout := max(o.TimeoutSeconds, multipassMinLaunchTimeoutSeconds)
	args := []string{"launch", o.Image, "--name", o.Name, "--timeout", strconv.Itoa(timeout)}
	if o.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(o.CPUs))
	}
	if o.Memory != "" {
		args = append(args, "--memory", o.Memory)
	}
	if o.Disk != "" {
		args = append(args, "--disk", o.Disk)
	}
	if o.CloudInit != "" {
		args = append(args, "--cloud-init", "-")
	}
	return args
}

func (multipassBackend) ipv4(ctx context.Context, name string) (string, error) {
	r, err := multipassRunner("info " + name)
	if err != nil {
		return "", err
	}
	res, err := r.Run(ctx, "info", "--format", "json", name)
	if err != nil {
		return "", fmt.Errorf("hostler: multipass: info %s: %w", name, err)
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("hostler: multipass: info %s: exit %d: %s", name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseMultipassInfoIPv4([]byte(res.Stdout), name)
}

func (multipassBackend) exists(ctx context.Context, name string) (bool, error) {
	r, err := multipassRunner("list " + name)
	if err != nil {
		return false, err
	}
	res, err := r.Run(ctx, "list", "--format", "json")
	if err != nil {
		return false, fmt.Errorf("hostler: multipass: list: %w", err)
	}
	if res.ExitCode != 0 {
		return false, fmt.Errorf("hostler: multipass: list: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return parseMultipassListHas([]byte(res.Stdout), name)
}

func (multipassBackend) exec(ctx context.Context, name string, argv []string) (cli.Result, error) {
	r, err := multipassRunner("exec on " + name)
	if err != nil {
		return cli.Result{}, err
	}
	args := append([]string{"exec", name, "--", "sudo", "--"}, argv...)
	res, err := r.Run(ctx, args...)
	if err != nil {
		return res, fmt.Errorf("hostler: multipass: exec on %s: %w", name, err)
	}
	return res, nil
}

func (b multipassBackend) remove(ctx context.Context, name string) error {
	found, err := b.exists(ctx, name)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	r, err := multipassRunner("delete " + name)
	if err != nil {
		return err
	}
	res, err := r.Run(ctx, "delete", "--purge", name)
	if err != nil {
		return fmt.Errorf("hostler: multipass: delete %s: %w", name, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("hostler: multipass: delete %s: exit %d: %s", name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func parseMultipassInfoIPv4(data []byte, name string) (string, error) {
	var doc struct {
		Info map[string]struct {
			IPv4 []string `json:"ipv4"`
		} `json:"info"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("hostler: multipass: parse info: %w", err)
	}
	entry, ok := doc.Info[name]
	if !ok {
		return "", fmt.Errorf("hostler: multipass: instance %s not in info output", name)
	}
	if len(entry.IPv4) == 0 {
		return "", nil
	}
	return entry.IPv4[0], nil
}

func parseMultipassListHas(data []byte, name string) (bool, error) {
	var doc struct {
		List []struct {
			Name string `json:"name"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return false, fmt.Errorf("hostler: multipass: parse list: %w", err)
	}
	for _, e := range doc.List {
		if e.Name == name {
			return true, nil
		}
	}
	return false, nil
}
