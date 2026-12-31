package hostler

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const nameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

type KeyPair struct {
	PrivateKeyPath string
	PublicKeyPath  string
	PublicKey      string
}

func RandomName(prefix string) string {
	if prefix == "" {
		prefix = "hostler"
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = nameAlphabet[int(b[i])%len(nameAlphabet)]
	}
	return prefix + "-" + string(b)
}

func GenerateKeyPair(dir, keyType string) (KeyPair, error) {
	var args []string
	switch keyType {
	case "", "ed25519":
		keyType = "ed25519"
		args = []string{"-t", "ed25519"}
	case "rsa":
		args = []string{"-t", "rsa", "-b", "2048"}
	default:
		return KeyPair{}, fmt.Errorf("hostler: unsupported key type %q", keyType)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return KeyPair{}, fmt.Errorf("hostler: resolve key dir: %w", err)
	}
	var private string
	for {
		private = filepath.Join(absDir, "id_"+keyType+"_"+RandomName("key"))
		_, err := os.Stat(private)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return KeyPair{}, fmt.Errorf("hostler: key dir %s: %w", absDir, err)
		}
	}
	args = append([]string{"-q", "-N", ""}, append(args, "-f", private)...)
	if out, err := exec.Command("ssh-keygen", args...).CombinedOutput(); err != nil {
		return KeyPair{}, fmt.Errorf("hostler: ssh-keygen: %w: %s", err, strings.TrimSpace(string(out)))
	}
	pub, err := readTrimmed(private + ".pub")
	if err != nil {
		return KeyPair{}, err
	}
	return KeyPair{PrivateKeyPath: private, PublicKeyPath: private + ".pub", PublicKey: pub}, nil
}

func CloudInitForUser(user, publicKey string) string {
	return normalizeCloudInit(fmt.Sprintf(`users:
  - name: %s
    sudo: ALL=(ALL) NOPASSWD:ALL
    groups: users, admin
    shell: /bin/bash
    ssh_authorized_keys:
      - %s
`, user, strings.TrimSpace(publicKey)))
}

var userDataMarkers = []string{"#cloud-config", "#!", "#include", "#cloud-boothook", "#part-handler", "#upstart-job", "## template:"}

func normalizeCloudInit(content string) string {
	body := strings.TrimSpace(content)
	for _, m := range userDataMarkers {
		if strings.HasPrefix(body, m) {
			return body + "\n"
		}
	}
	return "#cloud-config\n" + body + "\n"
}

func readTrimmed(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("hostler: read %s: %w", path, err)
	}
	return strings.TrimSpace(string(b)), nil
}
