package hostler

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MooseTheRebel/hostler/internal/cli"
)

type lxdBackend struct{}

func lxdRunner(op string) (*cli.Runner, error) {
	r, err := cli.New("lxc", "list", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("hostler: lxd: %s: %w", op, err)
	}
	return r, nil
}

func (lxdBackend) run(ctx context.Context, op string, args ...string) (cli.Result, error) {
	r, err := lxdRunner(op)
	if err != nil {
		return cli.Result{}, err
	}
	res, err := r.Run(ctx, args...)
	if err != nil {
		return res, fmt.Errorf("hostler: lxd: %s: %w", op, err)
	}
	if res.ExitCode != 0 {
		return res, fmt.Errorf("hostler: lxd: %s: exit %d: %s", op, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return res, nil
}

func (b lxdBackend) launchOnce(ctx context.Context, o LaunchOptions) error {
	op := "launch " + o.Name
	args := []string{"init", o.Image, o.Name}
	if o.VM {
		args = append(args, "--vm")
	}
	if o.CPUs > 0 {
		args = append(args, "-c", "limits.cpu="+strconv.Itoa(o.CPUs))
	}
	if o.Memory != "" {
		args = append(args, "-c", "limits.memory="+lxdSize(o.Memory))
	}
	if o.Disk != "" {
		args = append(args, "-d", "root,size="+lxdSize(o.Disk))
	}
	if _, err := b.run(ctx, op, args...); err != nil {
		return err
	}
	if o.CloudInit != "" {
		if _, err := b.run(ctx, op, "config", "set", o.Name, "cloud-init.user-data", o.CloudInit); err != nil {
			return err
		}
	}
	_, err := b.run(ctx, op, "start", o.Name)
	return err
}

func (b lxdBackend) list(ctx context.Context, name string) (string, bool, error) {
	res, err := b.run(ctx, "list "+name, "list", name, "--format", "json")
	if err != nil {
		return "", false, err
	}
	return parseLXDListIPv4([]byte(res.Stdout), name)
}

func (b lxdBackend) ipv4(ctx context.Context, name string) (string, error) {
	ip, found, err := b.list(ctx, name)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("hostler: lxd: instance %s not found", name)
	}
	return ip, nil
}

func (b lxdBackend) exists(ctx context.Context, name string) (bool, error) {
	_, found, err := b.list(ctx, name)
	return found, err
}

func (b lxdBackend) exec(ctx context.Context, name string, argv []string) (cli.Result, error) {
	r, err := lxdRunner("exec on " + name)
	if err != nil {
		return cli.Result{}, err
	}
	res, err := r.Run(ctx, append([]string{"exec", name, "--"}, argv...)...)
	if err != nil {
		return res, fmt.Errorf("hostler: lxd: exec on %s: %w", name, err)
	}
	return res, nil
}

func (b lxdBackend) remove(ctx context.Context, name string) error {
	found, err := b.exists(ctx, name)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	_, err = b.run(ctx, "delete "+name, "delete", "--force", name)
	return err
}

func lxdSize(s string) string {
	n := len(s)
	if n < 2 || !strings.ContainsRune("KMGTkmgt", rune(s[n-1])) || strings.Trim(s[:n-1], "0123456789.") != "" {
		return s
	}
	return s[:n-1] + strings.ToUpper(s[n-1:]) + "iB"
}

func parseLXDListIPv4(data []byte, name string) (string, bool, error) {
	var doc []struct {
		Name  string `json:"name"`
		State struct {
			Network map[string]struct {
				Addresses []struct {
					Family  string `json:"family"`
					Address string `json:"address"`
					Scope   string `json:"scope"`
				} `json:"addresses"`
			} `json:"network"`
		} `json:"state"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", false, fmt.Errorf("hostler: lxd: parse list: %w", err)
	}
	for _, e := range doc {
		if e.Name != name {
			continue
		}
		nics := make([]string, 0, len(e.State.Network))
		for n := range e.State.Network {
			nics = append(nics, n)
		}
		sort.Slice(nics, func(i, j int) bool {
			if (nics[i] == "eth0") != (nics[j] == "eth0") {
				return nics[i] == "eth0"
			}
			return nics[i] < nics[j]
		})
		for _, n := range nics {
			for _, a := range e.State.Network[n].Addresses {
				if a.Family == "inet" && a.Scope == "global" {
					return a.Address, true, nil
				}
			}
		}
		return "", true, nil
	}
	return "", false, nil
}
