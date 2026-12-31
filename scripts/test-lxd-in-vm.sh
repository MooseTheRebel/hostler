#!/usr/bin/env bash
# Usage: scripts/test-lxd-in-vm.sh  (runs the LXD Go suite inside a throwaway Multipass VM)
set -euo pipefail

cd "$(dirname "$0")/.."
vm="hostler-lxdtest-$(head -c4 /dev/urandom | xxd -p)"
tmo="$(command -v gtimeout || command -v timeout)" || { echo "error: gtimeout/timeout not found (brew install coreutils)" >&2; exit 1; }
logs="$(mktemp -d)"
child=""

step() {
    echo "==> [$(date +%T)] $*"
}

cleanup() {
    step "Deleting $vm"
    "$tmo" 300 multipass delete --purge "$vm" >/dev/null 2>&1 || true
    rm -rf "$logs"
}

interrupted() {
    if [[ -n "$child" ]]; then
        pkill -TERM -P "$child" 2>/dev/null || true
    fi
    echo "error: interrupted" >&2
    exit 130
}

trap cleanup EXIT
trap interrupted INT TERM HUP

bounded() {
    local limit="$1" out="$2"
    shift 2
    ( "$tmo" --kill-after=30 "$limit" "$@" </dev/null 2>&1 | tee "$out" ) &
    child=$!
    local rc=0
    wait "$child" || rc=$?
    child=""
    return "$rc"
}

vm_run() {
    local name="$1" limit="$2" script
    script="$(cat)"$'\n'"echo HOSTLER-STEP-OK:$name"
    bounded "$limit" "$logs/$name" multipass exec "$vm" -- bash -euo pipefail -c "$script"
    if ! grep -qx "HOSTLER-STEP-OK:$name" "$logs/$name"; then
        echo "error: step $name exited without its completion sentinel" >&2
        exit 1
    fi
}

vm_epoch() {
    local t
    t="$("$tmo" 30 multipass exec "$vm" -- date +%s </dev/null 2>/dev/null)" || true
    if ! [[ "$t" =~ ^[0-9]+$ ]]; then
        echo "error: could not read the clock of $vm (got '$t')" >&2
        exit 1
    fi
    echo "$t"
}

sync_clock() {
    local guest skew
    guest="$(vm_epoch)"
    skew=$(( guest - $(date +%s) ))
    step "Clock skew $vm vs host: ${skew#-}s"
    if (( ${skew#-} > 60 )); then
        "$tmo" 30 multipass exec "$vm" -- sudo date -u -s "@$(date +%s)" </dev/null >/dev/null
        "$tmo" 30 multipass exec "$vm" -- sudo timedatectl set-ntp true </dev/null || true
        guest="$(vm_epoch)"
        skew=$(( guest - $(date +%s) ))
        step "Clock set from host; skew now ${skew#-}s"
        if (( ${skew#-} > 60 )); then
            echo "error: could not fix clock skew on $vm" >&2
            exit 1
        fi
    fi
}

step "Launching $vm"
bounded 960 "$logs/launch" multipass launch lts --name "$vm" --cpus 2 --memory 4G --disk 20G --timeout 900
sync_clock

step "Provisioning $vm"
vm_run provision 1500 <<'EOF'
echo "--- snap install lxd"
sudo snap install lxd
sudo lxd init --auto
sudo usermod -aG lxd ubuntu
echo "--- go"
if ! sudo snap install go --channel=1.26/stable --classic; then
    arch="$(dpkg --print-architecture)"
    ver="$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all' | python3 -c 'import json, sys; print(next(r["version"] for r in json.load(sys.stdin) if r["version"].startswith("go1.26")))')"
    curl -fsSL "https://go.dev/dl/${ver}.linux-${arch}.tar.gz" | sudo tar -C /usr/local -xzf -
    sudo ln -sf /usr/local/go/bin/go /usr/local/bin/go
fi
echo "--- apt"
sudo DEBIAN_FRONTEND=noninteractive apt-get update -q </dev/null
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q openssh-client </dev/null
mkdir -p /home/ubuntu/hostler
EOF

step "Copying repository"
COPYFILE_DISABLE=1 tar --no-xattrs --exclude ./.git \
    -czf - . | "$tmo" 120 multipass exec "$vm" -- tar -xzf - -C /home/ubuntu/hostler

sync_clock

step "Running Go LXD tests in $vm"
vm_run gotest 3000 <<'EOF'
export PATH="/snap/bin:/usr/local/go/bin:$PATH"
cd /home/ubuntu/hostler
go version
sudo lxc version
echo "--- Go LXD tests as $(id -un) without the lxd group (sudo -n auto-detect path)"
nogroups=(sudo setpriv --reuid=ubuntu --regid=ubuntu --clear-groups env HOME=/home/ubuntu PATH="$PATH")
if "${nogroups[@]}" lxc list --format csv >/dev/null 2>&1; then
    echo "error: lxc works without the lxd group; the sudo path would not be exercised" >&2
    exit 1
fi
"${nogroups[@]}" sudo -n lxc list --format csv >/dev/null
"${nogroups[@]}" HOSTLER_REQUIRE_BACKEND=lxd go test -count=1 -timeout 45m -run LXD -v ./...
echo "--- LXD images used"
sudo lxc image list --format csv -c lfd
echo "--- leftover LXD instances (expect none)"
test -z "$(sudo lxc list --format csv -c n)"
EOF
step "LXD tests passed in $vm"
