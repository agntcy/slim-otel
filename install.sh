#!/usr/bin/env bash
# Copyright AGNTCY Contributors (https://github.com/agntcy)
# SPDX-License-Identifier: Apache-2.0
#
# Install slim-otelcol — the SLIM OpenTelemetry Collector distribution
# (Linux and macOS on Apple Silicon only). On Windows, run in PowerShell:
#   irm https://raw.githubusercontent.com/agntcy/slim-otel/main/install.ps1 | iex
# or `winget install AGNTCY.slim-otelcol` once the package is available, or
# download slim-otelcol-windows-amd64.zip (or slim-otelcol-windows-arm64.zip on
# Windows on ARM, where published) from the GitHub release page.
#
# Usage:
#   bash <(curl -fsSL https://raw.githubusercontent.com/agntcy/slim-otel/main/install.sh)
#
# Environment overrides:
#   SLIM_OTEL_VERSION                         Install a specific version such as 0.4.0,
#                                             v0.4.0, or v0.4.0.
#   SLIM_OTEL_INSTALL_DIR                     Directory to place the slim-otelcol binary.
#   SLIM_OTEL_RELEASES_FEED_URL               Override the releases Atom feed URL used to
#                                             resolve the latest version (tried first).
#   SLIM_OTEL_RELEASES_API_URL                Override the GitHub releases API URL used as
#                                             a fallback to resolve the latest version.
#   SLIM_OTEL_RELEASE_DOWNLOAD_BASE_URL       Override the release asset download base URL.
#   GITHUB_TOKEN                              Optional token used for the releases API call
#                                             to avoid anonymous rate limits.

set -euo pipefail

REPO_OWNER="agntcy"
REPO_NAME="slim-otel"
BINARY_NAME="slim-otelcol"
RELEASE_PREFIX="v"
DEFAULT_RELEASES_FEED_URL="https://github.com/${REPO_OWNER}/${REPO_NAME}/releases.atom"
DEFAULT_RELEASES_API_URL="https://api.github.com/repos/${REPO_OWNER}/${REPO_NAME}/releases?per_page=100"
DEFAULT_RELEASE_DOWNLOAD_BASE_URL="https://github.com/${REPO_OWNER}/${REPO_NAME}/releases/download"

usage() {
  cat <<'EOF'
Install slim-otelcol from published GitHub release assets.

Usage:
  bash install.sh

Environment overrides:
  SLIM_OTEL_VERSION                         Install a specific version such as 0.4.0,
                                            v0.4.0, or v0.4.0.
  SLIM_OTEL_INSTALL_DIR                     Directory to place the slim-otelcol binary.
  SLIM_OTEL_RELEASES_FEED_URL               Override the releases Atom feed URL used to
                                            resolve the latest version (tried first).
  SLIM_OTEL_RELEASES_API_URL                Override the GitHub releases API URL used as
                                            a fallback to resolve the latest version.
  SLIM_OTEL_RELEASE_DOWNLOAD_BASE_URL       Override the release asset download base URL.
  GITHUB_TOKEN                              Optional token used for the releases API call
                                            to avoid anonymous rate limits.
EOF
}

log() {
  printf '==> %s\n' "$*" >&2
}

warn() {
  printf 'warning: %s\n' "$*" >&2
}

die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

have_cmd() {
  command -v "$1" >/dev/null 2>&1
}

require_cmd() {
  have_cmd "$1" || die "$1 is required"
}

fetch_to_file() {
  local url="$1"
  local destination="$2"

  if have_cmd curl; then
    curl -fsSL --retry 3 "$url" -o "$destination"
    return
  fi

  if have_cmd wget; then
    wget -qO "$destination" "$url"
    return
  fi

  die "curl or wget is required"
}

fetch_text() {
  local url="$1"

  if have_cmd curl; then
    curl -fsSL --retry 3 "$url"
    return
  fi

  if have_cmd wget; then
    wget -qO- "$url"
    return
  fi

  die "curl or wget is required"
}

fetch_api() {
  local url="$1"

  if have_cmd curl; then
    if [[ -n "${GITHUB_TOKEN:-}" ]]; then
      curl -fsSL --retry 3 -H "Authorization: Bearer ${GITHUB_TOKEN}" "$url"
    else
      curl -fsSL --retry 3 "$url"
    fi
    return
  fi

  if have_cmd wget; then
    if [[ -n "${GITHUB_TOKEN:-}" ]]; then
      wget -qO- --header="Authorization: Bearer ${GITHUB_TOKEN}" "$url"
    else
      wget -qO- "$url"
    fi
    return
  fi

  die "curl or wget is required"
}

normalize_version() {
  local requested="$1"

  case "$requested" in
    "${RELEASE_PREFIX}"*)
      printf '%s\n' "${requested#${RELEASE_PREFIX}}"
      ;;
    v*)
      printf '%s\n' "${requested#v}"
      ;;
    *)
      printf '%s\n' "$requested"
      ;;
  esac
}

resolve_release_tag() {
  if [[ -n "${SLIM_OTEL_VERSION:-}" ]]; then
    local requested_version
    requested_version="$(normalize_version "$SLIM_OTEL_VERSION")"
    [[ -n "$requested_version" ]] || die "SLIM_OTEL_VERSION must not be empty"
    printf '%s\n' "${RELEASE_PREFIX}${requested_version}"
    return
  fi

  local feed_url api_url body matches tag
  feed_url="${SLIM_OTEL_RELEASES_FEED_URL:-$DEFAULT_RELEASES_FEED_URL}"
  api_url="${SLIM_OTEL_RELEASES_API_URL:-$DEFAULT_RELEASES_API_URL}"

  # Prefer the public Atom feed: it is not subject to the anonymous GitHub API
  # rate limit. It only lists the most recent releases, so fall back to the
  # REST API when none of them belongs to this component.
  if body="$(fetch_text "$feed_url" 2>/dev/null)"; then
    matches="$(grep -oE "/releases/tag/${RELEASE_PREFIX}[0-9]+\.[0-9]+\.[0-9]+\"" <<<"$body" || true)"
    if [[ -n "$matches" ]]; then
      tag="${matches%%$'\n'*}"
      tag="${tag##*/releases/tag/}"
      printf '%s\n' "${tag%\"}"
      return
    fi
  fi

  body="$(fetch_api "$api_url")" \
    || die "failed to resolve the latest release from $feed_url or $api_url (set SLIM_OTEL_VERSION to skip this lookup)"

  matches="$(grep -oE "\"tag_name\"[[:space:]]*:[[:space:]]*\"${RELEASE_PREFIX}[0-9]+\.[0-9]+\.[0-9]+\"" <<<"$body" || true)"
  [[ -n "$matches" ]] || die "no ${RELEASE_PREFIX}* release found at $api_url (set SLIM_OTEL_VERSION to override)"
  tag="${matches%%$'\n'*}"
  tag="${tag##*:}"
  tag="${tag//[[:space:]\"]/}"
  printf '%s\n' "$tag"
}

resolve_install_dir() {
  if [[ -n "${SLIM_OTEL_INSTALL_DIR:-}" ]]; then
    printf '%s\n' "$SLIM_OTEL_INSTALL_DIR"
    return
  fi

  if [[ "$(id -u)" -eq 0 ]]; then
    printf '/usr/local/bin\n'
    return
  fi

  if [[ -n "${XDG_BIN_HOME:-}" ]]; then
    printf '%s\n' "$XDG_BIN_HOME"
    return
  fi

  printf '%s/.local/bin\n' "$HOME"
}

compute_sha256() {
  local path="$1"

  if have_cmd sha256sum; then
    sha256sum "$path" | awk '{print $1}'
    return
  fi

  if have_cmd shasum; then
    shasum -a 256 "$path" | awk '{print $1}'
    return
  fi

  if have_cmd openssl; then
    openssl dgst -sha256 "$path" | awk '{print $NF}'
    return
  fi

  die "sha256sum, shasum, or openssl is required"
}

cleanup() {
  if [[ -n "${work_dir:-}" && -d "${work_dir:-}" ]]; then
    rm -rf "$work_dir"
  fi
}

resolve_target() {
  local os arch
  os="$(uname -s)"
  arch="$(uname -m)"

  case "$os" in
    Linux)
      case "$arch" in
        x86_64|amd64) printf 'linux-amd64\n' ;;
        aarch64|arm64) printf 'linux-arm64\n' ;;
        *) die "unsupported Linux architecture ${arch}; supported targets are x86_64 and aarch64" ;;
      esac
      ;;
    Darwin)
      case "$arch" in
        aarch64|arm64) printf 'macos-arm64\n' ;;
        x86_64|amd64) die "no prebuilt slim-otelcol is published for Intel macOS; build it from source, see https://github.com/${REPO_OWNER}/${REPO_NAME}#building-the-collector" ;;
        *) die "unsupported macOS architecture ${arch}; slim-otelcol is only published for Apple Silicon (arm64)" ;;
      esac
      ;;
    *)
      die "this installer supports Linux and macOS hosts only; on Windows, run 'irm https://raw.githubusercontent.com/${REPO_OWNER}/${REPO_NAME}/main/install.ps1 | iex' in PowerShell, run 'winget install AGNTCY.slim-otelcol', or download slim-otelcol-windows-amd64.zip (x64) or slim-otelcol-windows-arm64.zip (ARM64) from https://github.com/${REPO_OWNER}/${REPO_NAME}/releases"
      ;;
  esac
}


if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  usage
  exit 0
fi

require_cmd mktemp
require_cmd install
require_cmd mv
require_cmd awk

release_tag="$(resolve_release_tag)"
version="${release_tag#${RELEASE_PREFIX}}"
target="$(resolve_target)"
install_dir="$(resolve_install_dir)"
release_download_base_url="${SLIM_OTEL_RELEASE_DOWNLOAD_BASE_URL:-$DEFAULT_RELEASE_DOWNLOAD_BASE_URL}"
release_dir_url="${release_download_base_url%/}/${release_tag}"
asset_name="slim-otelcol-${target}"
checksum_name="sha256sums.txt"
asset_url="${release_dir_url}/${asset_name}"
checksum_url="${release_dir_url}/${checksum_name}"

work_dir="$(mktemp -d)"
trap cleanup EXIT

binary_path="${work_dir}/${asset_name}"
checksum_path="${work_dir}/${checksum_name}"

log "downloading ${asset_name}"
fetch_to_file "$asset_url" "$binary_path"

log "downloading ${checksum_name}"
fetch_to_file "$checksum_url" "$checksum_path"

expected_sha="$(awk -v name="$asset_name" '$2 == name || $2 == "*" name { print $1; exit }' "$checksum_path" | tr '[:upper:]' '[:lower:]')"
actual_sha="$(compute_sha256 "$binary_path" | tr '[:upper:]' '[:lower:]')"
[[ -n "$expected_sha" ]] || die "${checksum_name} did not contain a SHA-256 value for ${asset_name}"
[[ "$expected_sha" == "$actual_sha" ]] || die "downloaded binary checksum mismatch"

log "verified ${asset_name}"

mkdir -p "$install_dir" || die "could not create ${install_dir}; rerun with sudo or set SLIM_OTEL_INSTALL_DIR"
[[ -w "$install_dir" ]] || die "could not write to ${install_dir}; rerun with sudo or set SLIM_OTEL_INSTALL_DIR"

destination="${install_dir}/${BINARY_NAME}"
staged_destination="$(mktemp "${install_dir}/.${BINARY_NAME}.tmp.XXXXXX")"

install -m 0755 "$binary_path" "$staged_destination"
mv "$staged_destination" "$destination"

log "installed ${BINARY_NAME} ${version} to ${destination}"

case ":${PATH}:" in
  *":${install_dir}:"*)
    ;;
  *)
    warn "${install_dir} is not on PATH"
    warn "add it with: export PATH=\"${install_dir}:\$PATH\""
    ;;
esac
