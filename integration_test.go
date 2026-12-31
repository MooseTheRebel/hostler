package hostler_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MooseTheRebel/hostler"
)

func requireBackend(t *testing.T, backend string) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test skipped in -short mode")
	}
	if hostler.Available(backend) {
		return
	}
	for _, b := range strings.Split(os.Getenv("HOSTLER_REQUIRE_BACKEND"), ",") {
		if strings.TrimSpace(b) == backend {
			t.Fatalf("backend %s required but not available", backend)
		}
	}
	t.Skipf("backend %s not available", backend)
}

func sshWithPinnedKey(t *testing.T, inst *hostler.Instance, user, privateKeyPath, knownHostsLine string) string {
	t.Helper()
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHosts, []byte(knownHostsLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ssh", //nolint:gosec // test connects with arguments it controls
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile="+knownHosts,
		"-o", "BatchMode=yes",
		"-i", privateKeyPath,
		user+"@"+inst.IPv4, "echo ok").CombinedOutput()
	if err != nil {
		t.Fatalf("ssh: %v: %s", err, out)
	}
	return string(out)
}

func launchExistingNameKeepsInstance(t *testing.T, opts hostler.LaunchOptions) {
	t.Helper()
	inst, err := hostler.Launch(&opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = inst.Delete() })
	again := opts
	again.Name = inst.Name
	again.Attempts = 1
	if _, err := hostler.Launch(&again); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second Launch err = %v", err)
	}
	if _, err := hostler.Get(opts.Backend, inst.Name); err != nil {
		t.Fatalf("Get after duplicate launch: %v", err)
	}
	if err := inst.Delete(); err != nil {
		t.Fatal(err)
	}
}
