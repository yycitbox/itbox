#!/usr/bin/env bash
# scripts/install-gpu.sh on a pretend server: fake commands stand in for apt,
# Docker and the card. Nothing is installed and nothing leaves this machine.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

fake() { printf '#!/usr/bin/env bash\n%s\n' "$2" > "$tmp/bin/$1"; chmod +x "$tmp/bin/$1"; }

# A new server: an Ubuntu with Docker, an NVIDIA card, no driver, no toolkit.
fresh() {
  rm -rf "$tmp"/*; mkdir -p "$tmp/bin" "$tmp/pci/0000:01:00.0"
  echo 0x10de > "$tmp/pci/0000:01:00.0/vendor"
  echo 0x030000 > "$tmp/pci/0000:01:00.0/class"
  echo 'ID=ubuntu' > "$tmp/os-release"
  echo '{}' > "$tmp/daemon.json"
  : > "$tmp/log"
  fake sudo 'exec "$@"'
  fake curl 'echo text'
  fake gpg 'cat >/dev/null'
  fake systemctl 'echo "systemctl $*" >> "$LOG"'
  fake ubuntu-drivers 'echo "ubuntu-drivers $*" >> "$LOG"'
  fake nvidia-smi '[ -e "$T/driver" ] || exit 9'
  fake apt-get 'echo "apt-get $*" >> "$LOG"
case "$*" in *nvidia-container-toolkit*)
  printf "#!/usr/bin/env bash\necho \"nvidia-ctk \$*\" >> \"\$LOG\"\necho nvidia > \"\$T/daemon.json\"\n" > "$T/bin/nvidia-ctk"
  chmod +x "$T/bin/nvidia-ctk" ;;
esac'
  fake docker 'echo "docker $*" >> "$LOG"
case "$*" in
  "compose version --short") echo "${COMPOSE:-2.30.0}" ;;
  run*) [ ! -e "$T/broken" ] || exit 1; echo "NVIDIA GeForce RTX 3090, 24576 MiB" ;;
esac'
}

run() { # run -> sets $out and $code
  code=0
  out=$(PATH="$tmp/bin:/usr/bin:/bin" T="$tmp" LOG="$tmp/log" \
    GPU_SYS_PCI="$tmp/pci" GPU_OS_RELEASE="$tmp/os-release" GPU_DAEMON_JSON="$tmp/daemon.json" \
    GPU_APT_LIST="$tmp/nvidia.list" GPU_KEYRING="$tmp/keyring.gpg" \
    scripts/install-gpu.sh 2>&1) || code=$?
}
fail() { echo "FAIL $name: $1"; echo "$out"; cat "$tmp/log"; exit 1; }
exits()  { [ "$code" = "$1" ] || fail "exit $code, wanted $1"; }
says()   { grep -q -- "$1" <<<"$out" || fail "did not say '$1'"; }
did()    { grep -q -- "$1" "$tmp/log" || fail "did not run '$1'"; }
didnt()  { ! grep -q -- "$1" "$tmp/log" || fail "ran '$1'"; }

name="no card"; fresh; rm -r "$tmp/pci/0000:01:00.0"; run
exits 1; says "No NVIDIA graphics card"; didnt apt-get

name="no driver"; fresh; run
exits 0; did "ubuntu-drivers install"; says "sudo reboot"; didnt nvidia-container-toolkit; didnt restart

name="driver there, no toolkit"; fresh; touch "$tmp/driver"; run
exits 0; did "install -y nvidia-container-toolkit"; did "nvidia-ctk runtime configure --runtime=docker"
did "systemctl restart docker"; says "RTX 3090"; says "Use the graphics card"; didnt ubuntu-drivers

name="run again"; : > "$tmp/log"; run
exits 0; didnt apt-get; didnt "systemctl restart"; says "RTX 3090"

name="Docker cannot use the card"; fresh; touch "$tmp/driver" "$tmp/broken"; run
exits 1; says "Docker still can't use the card"

name="old Compose"; fresh; touch "$tmp/driver"; COMPOSE=2.20.1 run
exits 1; says "2.24"

name="Debian without a driver"; fresh; echo 'ID=debian' > "$tmp/os-release"; run
exits 1; says "Install the NVIDIA driver"; didnt ubuntu-drivers

echo ok
