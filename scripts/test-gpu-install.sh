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

# Everything is set up before the restart, so there is nothing to run after it.
name="no driver"; fresh; run
exits 0; did "ubuntu-drivers install"; did "install -y nvidia-container-toolkit"; did "nvidia-ctk runtime configure --runtime=docker"
says "Restart the server"; didnt "docker run"
did "DPkg::Lock::Timeout" # a new server is often busy installing its own updates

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

# --- What install.sh does with it (scripts/gpu-step.sh) ------------------------
step() { # step <answer> -> sets $out and $code
  code=0
  out=$(PATH="$tmp/bin:/usr/bin:/bin" T="$tmp" LOG="$tmp/log" GPU_WAIT=0 \
    GPU_SYS_PCI="$tmp/pci" GPU_OS_RELEASE="$tmp/os-release" GPU_DAEMON_JSON="$tmp/daemon.json" \
    GPU_APT_LIST="$tmp/nvidia.list" GPU_KEYRING="$tmp/keyring.gpg" \
    bash -c 'set -euo pipefail; . scripts/gpu-step.sh; gpu_offer; echo "starting the platform"; gpu_restart' <<<"$1" 2>&1) || code=$?
}
asked() { says "This server has an NVIDIA graphics card"; }
quiet() { ! grep -qi "graphics card" <<<"$out" || fail "spoke about a graphics card"; }
new_server() { fresh; fake mokutil 'echo "SecureBoot disabled"'; }

name="installer: no card"; new_server; rm -r "$tmp/pci/0000:01:00.0"; step y
exits 0; quiet; didnt apt-get; didnt reboot

name="installer: card already set up"; new_server; touch "$tmp/driver"; run; : > "$tmp/log"; step y
exits 0; quiet; didnt apt-get; didnt reboot

name="installer: answer no"; new_server; step n
exits 0; asked; didnt apt-get; didnt reboot; says "install-gpu.sh"

name="installer: just Enter means no"; new_server; step ""
exits 0; didnt apt-get

name="installer: yes, new driver"; new_server; step y
exits 0; asked; did "ubuntu-drivers install"; says "Restarting in"; did "systemctl reboot"
says "don't restart yet"
[ "$(grep -n "starting the platform" <<<"$out" | cut -d: -f1)" -lt "$(grep -n "Restarting in" <<<"$out" | cut -d: -f1)" ] || fail "restarted before the platform started"

name="installer: yes, driver already there"; new_server; touch "$tmp/driver"; step y
exits 0; did "install -y nvidia-container-toolkit"; didnt reboot

name="installer: Secure Boot"; new_server; fake mokutil 'echo "SecureBoot enabled"'; step y
exits 0; did "ubuntu-drivers install"; didnt reboot; says "Secure Boot"

name="installer: setup fails"; new_server; echo 'ID=debian' > "$tmp/os-release"; step y
exits 0; says "starting the platform"; says "could not be set up"; didnt reboot

# The whole installer, run again on a server where OfficeMarmot is already up
# (so its own web ports are taken), now saying yes to the card.
name="installer run again on a running server"; new_server
mkdir -p "$tmp/repo"; cp -r install.sh scripts "$tmp/repo/"; echo BASE_DOMAIN=localhost > "$tmp/repo/.env"
fake docker 'echo "docker $*" >> "$LOG"
case "$*" in
  "compose version"*) echo 2.30.0 ;;
  "compose ps -q nginx") echo abc123 ;;
  run*) echo "NVIDIA GeForce RTX 3090, 24576 MiB" ;;
esac'
fake ss 'echo "LISTEN 0 4096 0.0.0.0:80 0.0.0.0:*"'
fake ip 'exit 0'
code=0
out=$(PATH="$tmp/bin:/usr/bin:/bin" T="$tmp" LOG="$tmp/log" GPU_WAIT=0 \
  GPU_SYS_PCI="$tmp/pci" GPU_OS_RELEASE="$tmp/os-release" GPU_DAEMON_JSON="$tmp/daemon.json" \
  GPU_APT_LIST="$tmp/nvidia.list" GPU_KEYRING="$tmp/keyring.gpg" \
  "$tmp/repo/install.sh" <<<$'y\nn\ny' 2>&1) || code=$?
exits 0; did "ubuntu-drivers install"; did "compose up -d"; did "systemctl reboot"

echo ok
