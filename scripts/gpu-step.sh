# The graphics card part of install.sh, which sources this file: gpu_offer asks
# and sets the card up, gpu_restart finishes with the restart a new driver needs.

gpu_script="$(dirname "${BASH_SOURCE[0]}")/install-gpu.sh"
GPU_RESTART=""

gpu_offer() {
  local state=0 answer=""
  "$gpu_script" --check || state=$?
  [ "$state" -eq 2 ] || return 0 # no card, or it is ready already

  echo "-- Graphics card --"
  echo "This server has an NVIDIA graphics card. Setting it up lets the AI assistant"
  echo "answer much faster. It installs NVIDIA's software, and the server restarts at"
  echo "the end of the installation if the driver is new."
  read -r -p "Set up the graphics card? [y/N] " answer || true
  if ! [[ "$answer" =~ ^[Yy] ]]; then
    echo "Skipped. To do it later, run: ./scripts/install-gpu.sh"
  elif GPU_BY_INSTALLER=1 "$gpu_script"; then
    nvidia-smi >/dev/null 2>&1 || GPU_RESTART=1
  else
    echo "The graphics card could not be set up; the installation continues without it."
    echo "To try again: ./scripts/install-gpu.sh"
  fi
  echo
}

gpu_restart() {
  [ -n "$GPU_RESTART" ] || return 0
  local sudo=""
  [ "$(id -u)" -eq 0 ] || sudo=sudo
  echo
  echo "-- Restart --"
  # Secure Boot can ask for a password on the server's own screen while it
  # starts, so someone has to be there.
  if mokutil --sb-state 2>/dev/null | grep -q "SecureBoot enabled"; then
    echo "This server uses Secure Boot, so it is not restarted for you. When you can see"
    echo "its screen, run 'sudo reboot' and confirm the password if it asks for one."
    return 0
  fi
  echo "The server must restart to start using the graphics card. Everything comes back"
  echo "by itself after a few minutes; then open the AI Assistant page and press"
  echo "'Use the graphics card'."
  echo "Restarting in 30 seconds. Press Ctrl+C to cancel."
  sleep "${GPU_WAIT:-30}"
  $sudo systemctl reboot
}
