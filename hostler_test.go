package hostler

import (
	"regexp"
	"strings"
	"testing"
)

func TestAvailableUnknownBackend(t *testing.T) {
	if Available("podman") {
		t.Fatal("expected false")
	}
}

func TestLaunchUnknownBackend(t *testing.T) {
	_, err := Launch(&LaunchOptions{Backend: "podman"})
	if err == nil || err.Error() != `hostler: unknown backend "podman"` {
		t.Fatalf("got %v", err)
	}
}

func TestLaunchOptionDefaults(t *testing.T) {
	o := withDefaults(LaunchOptions{Backend: BackendMultipass, CloudInit: "  users: []\n"})
	if o.Image != "lts" || o.Attempts != 4 || o.TimeoutSeconds != 120 {
		t.Fatalf("got %+v", o)
	}
	if !regexp.MustCompile(`^hostler-[a-z0-9]{4}$`).MatchString(o.Name) {
		t.Fatalf("name %q", o.Name)
	}
	if o.CloudInit != "#cloud-config\nusers: []\n" {
		t.Fatalf("cloudinit %q", o.CloudInit)
	}
	if got := withDefaults(LaunchOptions{Backend: BackendLXD}).Image; got != "ubuntu:lts" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateName(t *testing.T) {
	for _, name := range []string{"a", "hostler-ab12", "c1", "x-y-z", strings.Repeat("a", 63)} {
		if err := validateName(BackendLXD, name); err != nil {
			t.Errorf("validateName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", "1abc", "-abc", "abc-", "a--b", "Hostler", "a_b", "a.b", "a b", "--help", strings.Repeat("a", 64)} {
		err := validateName(BackendMultipass, name)
		if want := `hostler: multipass: invalid instance name "` + name + `"`; err == nil || err.Error() != want {
			t.Errorf("validateName(%q) = %v, want %s", name, err, want)
		}
	}
}

func TestLaunchRejectsInvalidNameAndImage(t *testing.T) {
	_, err := Launch(&LaunchOptions{Backend: BackendLXD, Name: "Bad_Name"})
	if err == nil || err.Error() != `hostler: lxd: invalid instance name "Bad_Name"` {
		t.Fatalf("got %v", err)
	}
	_, err = Launch(&LaunchOptions{Backend: BackendMultipass, Name: "ok-name", Image: "--help"})
	if err == nil || err.Error() != `hostler: multipass: launch ok-name: invalid image "--help"` {
		t.Fatalf("got %v", err)
	}
}

func TestGetRejectsInvalidName(t *testing.T) {
	_, err := Get(BackendLXD, "--all")
	if err == nil || err.Error() != `hostler: lxd: invalid instance name "--all"` {
		t.Fatalf("got %v", err)
	}
}

func TestKnownHostsLineWithoutIPv4(t *testing.T) {
	inst := &Instance{Backend: BackendLXD, Name: "hostler-ab12"}
	_, err := inst.KnownHostsLine("ed25519")
	if err == nil || !strings.HasPrefix(err.Error(), "hostler: lxd: ") || !strings.Contains(err.Error(), "hostler-ab12") {
		t.Fatalf("got %v", err)
	}
}
