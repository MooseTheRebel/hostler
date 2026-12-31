package hostler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestGenerateKeyPairEd25519(t *testing.T) {
	kp, err := GenerateKeyPair(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{kp.PrivateKeyPath, kp.PublicKeyPath} {
		if !filepath.IsAbs(p) {
			t.Errorf("path %q is not absolute", p)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("stat %q: %v", p, err)
		}
	}
	if !strings.HasPrefix(kp.PublicKey, "ssh-ed25519 ") {
		t.Errorf("unexpected public key %q", kp.PublicKey)
	}
	if strings.HasSuffix(kp.PublicKey, "\n") {
		t.Error("public key has trailing newline")
	}
	info, err := os.Stat(kp.PrivateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("private key mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestGenerateKeyPairRSA(t *testing.T) {
	kp, err := GenerateKeyPair(t.TempDir(), "rsa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(kp.PublicKey, "ssh-rsa ") {
		t.Errorf("unexpected public key %q", kp.PublicKey)
	}
	out, err := exec.Command("ssh-keygen", "-l", "-f", kp.PublicKeyPath).Output() //nolint:gosec // test invokes ssh-keygen on a path it generated
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "2048 ") {
		t.Errorf("ssh-keygen -l = %q, want 2048-bit key", out)
	}
}

func TestGenerateKeyPairRejectsUnknownType(t *testing.T) {
	_, err := GenerateKeyPair(t.TempDir(), "dsa")
	if err == nil || !strings.Contains(err.Error(), `hostler: unsupported key type "dsa"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateKeyPairDirIsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := GenerateKeyPair(file, "ed25519")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.HasPrefix(err.Error(), "hostler: ") {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GenerateKeyPair did not return")
	}
}

func TestCloudInitForUser(t *testing.T) {
	got := CloudInitForUser("cloud-user", "ssh-ed25519 AAAA x\n")
	if !strings.HasPrefix(got, "#cloud-config\n") {
		t.Errorf("missing header: %q", got)
	}
	for _, want := range []string{
		"name: cloud-user",
		"sudo: ALL=(ALL) NOPASSWD:ALL",
		"groups: users, admin",
		"shell: /bin/bash",
		"ssh_authorized_keys:\n      - ssh-ed25519 AAAA x\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNormalizeCloudInit(t *testing.T) {
	cases := []struct{ in, want string }{
		{"users: []\n", "#cloud-config\nusers: []\n"},
		{"# my settings\nusers: []\n", "#cloud-config\n# my settings\nusers: []\n"},
		{"#include\nhttps://example.com/user-data\n", "#include\nhttps://example.com/user-data\n"},
		{"#cloud-boothook\necho hi\n", "#cloud-boothook\necho hi\n"},
		{"\n\n  #cloud-config\nusers: []\n", "#cloud-config\nusers: []\n"},
		{"#cloud-config\nusers: []\n", "#cloud-config\nusers: []\n"},
		{"#!/bin/sh\necho hi\n", "#!/bin/sh\necho hi\n"},
		{"#cloud-config-archive\n- type: text/cloud-config\n", "#cloud-config-archive\n- type: text/cloud-config\n"},
		{"## template: jinja\n#cloud-config\nhostname: {{ v1.local_hostname }}\n", "## template: jinja\n#cloud-config\nhostname: {{ v1.local_hostname }}\n"},
	}
	for _, c := range cases {
		if got := normalizeCloudInit(c.in); got != c.want {
			t.Errorf("normalizeCloudInit(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRandomName(t *testing.T) {
	re := regexp.MustCompile(`^hostler-[a-z0-9]{4}$`)
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		n := RandomName("hostler")
		if !re.MatchString(n) {
			t.Fatalf("bad name %q", n)
		}
		seen[n] = true
	}
	if len(seen) < 150 {
		t.Errorf("only %d distinct names in 200", len(seen))
	}
	if n := RandomName(""); !re.MatchString(n) {
		t.Errorf("bad default name %q", n)
	}
}
