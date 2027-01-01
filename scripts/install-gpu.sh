#!/usr/bin/env bash
# Gets an NVIDIA graphics card ready for OfficeMarmot on Ubuntu/Debian: the driver,
# the NVIDIA Container Toolkit, and a test that Docker can use the card.
# Safe to run again; it skips what is already done and never reboots by itself.
# install.sh offers to run it (scripts/gpu-step.sh).
#
# With --check it changes nothing and exits 0 if the card is ready, 2 if it
# still needs setting up, and 1 if there is no card this script can handle.
set -euo pipefail

# Only scripts/test-gpu-install.sh sets these.
PCI=${GPU_SYS_PCI:-/sys/bus/pci/devices}
OS_RELEASE=${GPU_OS_RELEASE:-/etc/os-release}
DAEMON_JSON=${GPU_DAEMON_JSON:-/etc/docker/daemon.json}
APT_LIST=${GPU_APT_LIST:-/etc/apt/sources.list.d/nvidia-container-toolkit.list}
KEYRING=${GPU_KEYRING:-/usr/share/keyrings/nvidia-container-toolkit-keyring.gpg}
REPO=https://nvidia.github.io/libnvidia-container

stop() { echo "$*" >&2; exit 1; }
SUDO=""; [ "$(id -u)" -eq 0 ] || SUDO=sudo

found=""
for d in "$PCI"/*; do
  # 0x10de is NVIDIA; class 0x03 is a display device.
  if [ "$(cat "$d/vendor" 2>/dev/null)" = 0x10de ] && [[ "$(cat "$d/class" 2>/dev/null)" == 0x03* ]]; then found=1; fi
done
if [ "${1:-}" = --check ]; then
  [ -n "$found" ] && command -v apt-get >/dev/null 2>&1 || exit 1
  nvidia-smi >/dev/null 2>&1 && command -v nvidia-ctk >/dev/null 2>&1 && grep -q nvidia "$DAEMON_JSON" 2>/dev/null || exit 2
  exit 0
fi

echo "== OfficeMarmot graphics card setup =="

# --- What must be there already ------------------------------------------------
[ -n "$found" ] || stop "No NVIDIA graphics card was found in this server."
command -v apt-get >/dev/null 2>&1 || stop "This script only supports Ubuntu/Debian (needs apt-get)."
command -v docker >/dev/null 2>&1 || stop "Docker is not installed. Run ./install.sh first, then this script."
compose=$($SUDO docker compose version --short 2>/dev/null || echo 0)
compose=${compose#v}
[ "$(printf '%s\n' 2.24 "$compose" | sort -V | head -1)" = 2.24 ] ||
  stop "Docker Compose 2.24 or newer is needed (this server has $compose). Update Docker first."

# A new server is often still installing its own updates: wait, don't fail.
apt() { $SUDO apt-get -o DPkg::Lock::Timeout=600 "$@"; }

# --- 1. Driver -----------------------------------------------------------------
new_driver=""
if ! nvidia-smi >/dev/null 2>&1; then
  ID=$(. "$OS_RELEASE" && echo "$ID")
  [ "$ID" = ubuntu ] ||
    stop "Install the NVIDIA driver for your system, reboot, and run this script again."
  echo "Installing the NVIDIA driver..."
  apt update
  apt install -y ubuntu-drivers-common
  $SUDO ubuntu-drivers install
  new_driver=1
else
  echo "Driver: working."
fi

# --- 2. NVIDIA Container Toolkit -----------------------------------------------
if command -v nvidia-ctk >/dev/null 2>&1; then
  echo "Container Toolkit: already installed."
else
  echo "Installing the NVIDIA Container Toolkit..."
  apt update
  apt install -y ca-certificates curl gnupg
  curl -fsSL "$REPO/gpgkey" | $SUDO gpg --dearmor --yes -o "$KEYRING"
  curl -fsSL "$REPO/stable/deb/nvidia-container-toolkit.list" |
    sed "s#deb https://#deb [signed-by=$KEYRING] https://#g" | $SUDO tee "$APT_LIST" >/dev/null
  apt update
  apt install -y nvidia-container-toolkit
fi

# Docker is restarted only if its settings changed, as that stops OfficeMarmot briefly.
before=$(cksum "$DAEMON_JSON" 2>/dev/null || true)
$SUDO nvidia-ctk runtime configure --runtime=docker
if [ "$before" != "$(cksum "$DAEMON_JSON" 2>/dev/null || true)" ]; then
  echo "Restarting Docker (OfficeMarmot stops for a moment)..."
  $SUDO systemctl restart docker
fi

# --- 3. Test -------------------------------------------------------------------
# A new driver only starts working after a restart, so it can't be tested yet.
if [ -n "$new_driver" ]; then
  echo
  if [ -n "${GPU_BY_INSTALLER:-}" ]; then
    echo "The card is set up. The installation continues; don't restart yet."
  else
    echo "Everything is installed. Restart the server to finish:"
    echo "  sudo reboot"
    echo "(With Secure Boot, confirm the password you just set, on the server's screen.)"
  fi
  exit 0
fi
echo "Testing that Docker can use the card..."
card=$($SUDO docker run --rm --gpus all ubuntu:24.04 nvidia-smi --query-gpu=name,memory.total --format=csv,noheader) ||
  stop "Docker still can't use the card. Restart the server and run this script again."

echo
echo "Ready: $card"
echo "Now open the AI Assistant page in OfficeMarmot and press 'Use the graphics card'."
