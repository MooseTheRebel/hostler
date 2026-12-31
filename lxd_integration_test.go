package hostler_test

import (
	"net"
	"strings"
	"testing"

	"github.com/MooseTheRebel/hostler"
)

func TestLXDLifecycle(t *testing.T) {
	requireBackend(t, hostler.BackendLXD)
	kp, err := hostler.GenerateKeyPair(t.TempDir(), "ed25519")
	if err != nil {
		t.Fatal(err)
	}
	inst, err := hostler.Launch(&hostler.LaunchOptions{
		Backend:   hostler.BackendLXD,
		CPUs:      1,
		Memory:    "1G",
		Disk:      "10G",
		CloudInit: hostler.CloudInitForUser("cloud-user", kp.PublicKey),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = inst.Delete() })

	if net.ParseIP(inst.IPv4).To4() == nil {
		t.Fatalf("IPv4 = %q", inst.IPv4)
	}
	if err := inst.WaitForCloudInit(600); err != nil {
		t.Fatal(err)
	}
	res, err := inst.Exec([]string{"id", "-u"})
	if err != nil || res.Stdout != "0\n" || res.ExitCode != 0 {
		t.Fatalf("id -u = %+v, %v", res, err)
	}
	res, err = inst.Exec([]string{"sh", "-c", "exit 7"})
	if err != nil || res.ExitCode != 7 {
		t.Fatalf("exit 7 = %+v, %v", res, err)
	}
	line, err := inst.KnownHostsLine("ed25519")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, inst.IPv4+" ssh-ed25519 ") {
		t.Fatalf("known hosts line = %q", line)
	}
	if got := sshWithPinnedKey(t, inst, "cloud-user", kp.PrivateKeyPath, line); got != "ok\n" {
		t.Fatalf("ssh output = %q", got)
	}
	got, err := hostler.Get(hostler.BackendLXD, inst.Name)
	if err != nil || got.IPv4 != inst.IPv4 {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if err := inst.Delete(); err != nil {
		t.Fatal(err)
	}
	if err := inst.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := hostler.Get(hostler.BackendLXD, inst.Name); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Get after delete err = %v", err)
	}
}

func TestLXDLaunchBadImageLeavesNothing(t *testing.T) {
	requireBackend(t, hostler.BackendLXD)
	name := hostler.RandomName("hostler")
	_, err := hostler.Launch(&hostler.LaunchOptions{
		Backend:  hostler.BackendLXD,
		Name:     name,
		Image:    "hostler-no-such-image",
		Attempts: 1,
	})
	if err == nil || !strings.HasPrefix(err.Error(), "hostler: lxd: launch ") {
		t.Fatalf("err = %v", err)
	}
	if _, err := hostler.Get(hostler.BackendLXD, name); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Get err = %v", err)
	}
}

func TestLXDLaunchTimeoutLeavesNothing(t *testing.T) {
	requireBackend(t, hostler.BackendLXD)
	name := hostler.RandomName("hostler")
	_, err := hostler.Launch(&hostler.LaunchOptions{
		Backend:        hostler.BackendLXD,
		Name:           name,
		Attempts:       1,
		TimeoutSeconds: 1,
	})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
	if _, err := hostler.Get(hostler.BackendLXD, name); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Get err = %v", err)
	}
}

func TestLXDLaunchExistingNameKeepsInstance(t *testing.T) {
	requireBackend(t, hostler.BackendLXD)
	launchExistingNameKeepsInstance(t, hostler.LaunchOptions{Backend: hostler.BackendLXD})
}

func TestLXDWaitForCloudInitMissingInstance(t *testing.T) {
	requireBackend(t, hostler.BackendLXD)
	inst := &hostler.Instance{Backend: hostler.BackendLXD, Name: hostler.RandomName("hostler")}
	err := inst.WaitForCloudInit(30)
	if err == nil || !strings.HasPrefix(err.Error(), "hostler: lxd: ") || !strings.Contains(err.Error(), inst.Name) {
		t.Fatalf("err = %v", err)
	}
}
