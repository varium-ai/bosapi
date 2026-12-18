#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
  cat <<'EOF'
Usage: ./install.sh [--source]

Run this script from a source checkout to verify Docker and start BOS API.
If Docker is missing or stopped, this script guides installation or starts it
before delegating to ./deploy/stack.sh up --source.
EOF
}

if [[ $# -gt 1 ]]; then
  usage >&2
  exit 2
fi
if [[ $# -eq 1 ]]; then
  case "$1" in
    --source) ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      usage >&2
      exit 2
      ;;
  esac
fi

is_interactive() {
  [[ -t 0 && -t 1 && "${BOS_NONINTERACTIVE:-0}" != "1" ]]
}

confirm_yes() {
  local prompt="$1" reply=""
  is_interactive || return 1
  printf '%s [y/N] ' "$prompt"
  read -r reply || return 1
  [[ "$reply" == "y" || "$reply" == "Y" || "$reply" == "yes" || "$reply" == "YES" ]]
}

wait_for_docker() {
  local max_wait="${1:-60}" elapsed=0
  printf 'Waiting for Docker daemon to become ready (up to %ss)...\n' "$max_wait"
  while [[ "$elapsed" -lt "$max_wait" ]]; do
    if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
      printf 'Docker daemon is ready.\n'
      return 0
    fi
    sleep 2
    elapsed=$((elapsed + 2))
  done
  return 1
}

try_start_macos_docker() {
  if [[ -d "/Applications/OrbStack.app" ]]; then
    printf 'Detected OrbStack. Starting OrbStack...\n'
    open -a OrbStack || return 1
    wait_for_docker 60
    return $?
  fi
  if [[ -d "/Applications/Docker.app" ]]; then
    printf 'Detected Docker Desktop. Starting Docker Desktop...\n'
    open -a Docker || return 1
    wait_for_docker 90
    return $?
  fi
  return 1
}

guide_install_docker() {
  local os_name
  os_name="$(uname -s)"
  case "$os_name" in
    Darwin)
      printf 'Docker is not installed on this macOS machine.\n' >&2
      if command -v brew >/dev/null 2>&1; then
        printf 'Recommended lightweight option: brew install --cask orbstack\n' >&2
        printf 'Alternative:                    brew install --cask docker\n' >&2
        if confirm_yes 'Install OrbStack via Homebrew now?'; then
          brew install --cask orbstack
          try_start_macos_docker && return 0
        fi
      else
        printf 'Install OrbStack (https://orbstack.dev) or Docker Desktop (https://docs.docker.com/desktop/setup/install/mac-install/), open it, then rerun ./install.sh.\n' >&2
      fi
      ;;
    Linux)
      printf 'Docker is not installed on this Linux host.\n' >&2
      if [[ -f /etc/os-release ]] && grep -q '^ID=ubuntu$' /etc/os-release && grep -q '^VERSION_ID="26.04"$' /etc/os-release; then
        printf 'Install Docker on Ubuntu 26.04 with: sudo bash deploy/install-docker.sh\n' >&2
        if confirm_yes 'Run sudo bash deploy/install-docker.sh now?'; then
          sudo bash "$repo_dir/deploy/install-docker.sh"
          return 0
        fi
      else
        printf 'Install Docker Engine with the official script: curl -fsSL https://get.docker.com | sh\n' >&2
        printf 'Docs: https://docs.docker.com/engine/install/\n' >&2
        if confirm_yes 'Run the official Docker install script (curl -fsSL https://get.docker.com | sh) now?'; then
          curl -fsSL https://get.docker.com | sh
          if command -v systemctl >/dev/null 2>&1; then
            sudo systemctl enable --now docker || true
          fi
          return 0
        fi
      fi
      ;;
    MINGW*|MSYS*|CYGWIN*)
      printf 'Docker is not installed or not on PATH in this Windows shell.\n' >&2
      printf 'On Windows PowerShell, run .\\install.ps1 or install Docker Desktop:\n' >&2
      printf '  winget install -e --id Docker.DockerDesktop\n' >&2
      printf 'Docs: https://docs.docker.com/desktop/setup/install/windows-install/\n' >&2
      ;;
    *)
      printf 'Docker is not installed or not on PATH. Install Docker Engine and Compose v2: https://docs.docker.com/get-docker/\n' >&2
      ;;
  esac
  exit 1
}

ensure_docker_ready() {
  if ! command -v docker >/dev/null 2>&1; then
    guide_install_docker
  fi

  if ! docker info >/dev/null 2>&1; then
    local os_name
    os_name="$(uname -s)"
    case "$os_name" in
      Darwin)
        if ! try_start_macos_docker; then
          printf 'Docker daemon is not running. Start OrbStack or Docker Desktop, then rerun ./install.sh.\n' >&2
          exit 1
        fi
        ;;
      Linux)
        printf 'Cannot access the Docker daemon.\n' >&2
        printf 'Start it with:            sudo systemctl enable --now docker\n' >&2
        printf 'Grant user access with:   sudo usermod -aG docker "%s" (then re-login)\n' "${USER:-your-user}" >&2
        exit 1
        ;;
      MINGW*|MSYS*|CYGWIN*)
        printf 'Docker daemon is not running. Launch Docker Desktop (or run .\\install.ps1 in PowerShell), then retry.\n' >&2
        exit 1
        ;;
      *)
        printf 'Cannot access the Docker daemon. Start Docker and rerun ./install.sh.\n' >&2
        exit 1
        ;;
    esac
  fi

  if ! docker compose version >/dev/null 2>&1; then
    printf 'Docker Compose v2 is unavailable. Update Docker or install the docker-compose-plugin, then rerun ./install.sh.\n' >&2
    exit 1
  fi
}

ensure_docker_ready
exec bash "$repo_dir/deploy/stack.sh" up --source
