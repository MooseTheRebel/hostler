package hostler

import (
	"net"
	"os"
	"slices"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseMultipassInfoIPv4(t *testing.T) {
	got, err := parseMultipassInfoIPv4(readTestdata(t, "multipass-info-running.json"), "hostler-capture")
	if err != nil {
		t.Fatal(err)
	}
	if ip := net.ParseIP(got); ip == nil || ip.To4() == nil {
		t.Fatalf("got %q", got)
	}
}

func TestParseMultipassInfoNoIP(t *testing.T) {
	got, err := parseMultipassInfoIPv4([]byte(`{"errors":[],"info":{"x":{"ipv4":[]}}}`), "x")
	if err != nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestMultipassLaunchTimeout(t *testing.T) {
	cases := map[int]string{0: "300", 120: "300", 300: "300", 900: "900"}
	for seconds, want := range cases {
		args := multipassLaunchArgs(LaunchOptions{Image: "lts", Name: "hostler-abcd", TimeoutSeconds: seconds})
		i := slices.Index(args, "--timeout")
		if i < 0 || i+1 >= len(args) || args[i+1] != want {
			t.Errorf("TimeoutSeconds %d: args %q, want --timeout %s", seconds, args, want)
		}
	}
}

func TestMultipassLaunchArgsCloudInitOnStdin(t *testing.T) {
	args := multipassLaunchArgs(LaunchOptions{Image: "lts", Name: "hostler-abcd", CloudInit: "#cloud-config\n"})
	if i := slices.Index(args, "--cloud-init"); i < 0 || args[i+1] != "-" {
		t.Errorf("args %q, want --cloud-init -", args)
	}
	if slices.Contains(multipassLaunchArgs(LaunchOptions{Image: "lts", Name: "hostler-abcd"}), "--cloud-init") {
		t.Error("--cloud-init passed without CloudInit")
	}
}

func TestParseMultipassListHas(t *testing.T) {
	data := readTestdata(t, "multipass-list.json")
	for name, want := range map[string]bool{"hostler-capture": true, "hostler-absent": false} {
		got, err := parseMultipassListHas(data, name)
		if err != nil || got != want {
			t.Fatalf("%s: got %v, %v", name, got, err)
		}
	}
}
