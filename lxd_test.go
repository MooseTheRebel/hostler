package hostler

import (
	"net"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseLXDListRunning(t *testing.T) {
	ip, found, err := parseLXDListIPv4(readTestdata(t, "lxc-list-running.json"), "c1")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if net.ParseIP(ip).To4() == nil || strings.HasPrefix(ip, "127.") {
		t.Fatalf("ip = %q", ip)
	}
}

func TestParseLXDListStarting(t *testing.T) {
	ip, found, err := parseLXDListIPv4(readTestdata(t, "lxc-list-starting.json"), "c1")
	if err != nil || !found || ip != "" {
		t.Fatalf("ip=%q found=%v err=%v", ip, found, err)
	}
}

func TestParseLXDListExactName(t *testing.T) {
	_, found, err := parseLXDListIPv4(readTestdata(t, "lxc-list-running.json"), "c")
	if err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestLXDUnavailableOnThisHost(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin only")
	}
	if Available("lxd") {
		t.Fatal("lxd reported available on darwin")
	}
	start := time.Now()
	_, err := Launch(&LaunchOptions{Backend: "lxd", Attempts: 1, TimeoutSeconds: 5})
	if err == nil || !strings.HasPrefix(err.Error(), "hostler: lxd:") {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 30*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
}

func TestParseLXDListPrefersEth0(t *testing.T) {
	data := []byte(`[{"name":"c1","state":{"network":{
		"eth1":{"addresses":[{"family":"inet","address":"10.0.1.5","scope":"global"}]},
		"eth0":{"addresses":[{"family":"inet","address":"10.0.0.5","scope":"global"}]}}}}]`)
	for i := 0; i < 20; i++ {
		ip, found, err := parseLXDListIPv4(data, "c1")
		if err != nil || !found || ip != "10.0.0.5" {
			t.Fatalf("ip=%q found=%v err=%v", ip, found, err)
		}
	}
}

func TestLXDSize(t *testing.T) {
	for in, want := range map[string]string{
		"1G":         "1GiB",
		"512m":       "512MiB",
		"2k":         "2KiB",
		"10T":        "10TiB",
		"1.5G":       "1.5GiB",
		"1GiB":       "1GiB",
		"1GB":        "1GB",
		"512MiB":     "512MiB",
		"50%":        "50%",
		"1073741824": "1073741824",
		"G":          "G",
		"":           "",
	} {
		if got := lxdSize(in); got != want {
			t.Errorf("lxdSize(%q) = %q, want %q", in, got, want)
		}
	}
}
