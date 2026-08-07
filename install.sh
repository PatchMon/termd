#!/bin/sh
# termd installer
# Usage: curl -fsSL https://raw.githubusercontent.com/PatchMon/termd/main/install.sh | sh
#
# Environment:
#   TERMD_INSTALL_DIR   — install path (default: /usr/local/bin)
#   TERMD_GITHUB_REPO   — owner/repo for releases (default: PatchMon/termd)

set -e

GITHUB_REPO="${TERMD_GITHUB_REPO:-PatchMon/termd}"

setup_colors() {
    if [ -t 1 ] && [ -n "$(tput colors 2>/dev/null)" ]; then
        RED='\033[0;31m'
        GREEN='\033[0;32m'
        YELLOW='\033[0;33m'
        BLUE='\033[0;34m'
        MAGENTA='\033[0;35m'
        CYAN='\033[0;36m'
        BOLD='\033[1m'
        RESET='\033[0m'
    else
        RED=''
        GREEN=''
        YELLOW=''
        BLUE=''
        MAGENTA=''
        CYAN=''
        BOLD=''
        RESET=''
    fi
}

info()    { printf "${BLUE}  ->  %s${RESET}\n" "$1"; }
success() { printf "${GREEN}  ✓   %s${RESET}\n" "$1"; }
warn()    { printf "${YELLOW}  !   %s${RESET}\n" "$1"; }
error()   { printf "${RED}  ✗   %s${RESET}\n" "$1" >&2; }

fatal() {
    error "$1"
    exit 1
}

banner() {
    printf "\n"
    printf "${MAGENTA}${BOLD}"
    printf "  ╭─────────────────────────────────╮\n"
    printf "  │                                 │\n"
    printf "  │         termd installer         │\n"
    printf "  │         terminal markdown       │\n"
    printf "  │                                 │\n"
    printf "  ╰─────────────────────────────────╯\n"
    printf "${RESET}"
    printf "\n"
}

detect_os() {
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    case "$os" in
        linux)   OS="linux" ;;
        darwin)  OS="darwin" ;;
        freebsd) OS="freebsd" ;;
        mingw*|msys*|cygwin*|win*)
            printf "\n"
            warn "Windows is not supported by this installer."
            warn "Download a .zip from GitHub releases:"
            printf "\n"
            info "https://github.com/${GITHUB_REPO}/releases"
            printf "\n"
            exit 1
            ;;
        *)
            fatal "Unsupported operating system: $os"
            ;;
    esac
    success "Detected OS: ${OS}"
}

detect_arch() {
    arch="$(uname -m)"
    case "$arch" in
        x86_64|amd64)   ARCH="amd64" ;;
        aarch64|arm64)  ARCH="arm64" ;;
        i386|i686)      ARCH="386" ;;
        armv7*|armv6*|armhf|arm)
            # Release archives label 32-bit ARM by its GOARM level.
            ARCH="armv7" ;;
        riscv64)        ARCH="riscv64" ;;
        *)
            fatal "Unsupported architecture: $arch"
            ;;
    esac
    success "Detected architecture: ${ARCH}"
}

detect_http_client() {
    if command -v curl >/dev/null 2>&1; then
        HTTP_CLIENT="curl"
    elif command -v wget >/dev/null 2>&1; then
        HTTP_CLIENT="wget"
    else
        fatal "Neither curl nor wget found."
    fi
    success "Using HTTP client: ${HTTP_CLIENT}"
}

http_get() {
    url="$1"
    output="$2"
    if [ "$HTTP_CLIENT" = "curl" ]; then
        if [ -n "$output" ]; then
            curl -fsSL -o "$output" "$url"
        else
            curl -fsSL "$url"
        fi
    else
        if [ -n "$output" ]; then
            wget -qO "$output" "$url"
        else
            wget -qO- "$url"
        fi
    fi
}

fetch_latest_version() {
    info "Fetching latest release..."
    RELEASE_JSON="$(http_get "https://api.github.com/repos/${GITHUB_REPO}/releases/latest")" || \
        fatal "Failed to fetch latest release."

    TAG="$(printf '%s' "$RELEASE_JSON" | grep '"tag_name"' | sed 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/')"
    if [ -z "$TAG" ]; then
        fatal "Could not determine the latest release tag."
    fi
    success "Latest version: ${TAG}"
}

download_and_install() {
    ARCHIVE="termd-${OS}-${ARCH}.tar.gz"
    DOWNLOAD_URL="https://github.com/${GITHUB_REPO}/releases/download/${TAG}/${ARCHIVE}"

    TMPDIR="$(mktemp -d)" || fatal "Failed to create temporary directory."
    trap 'rm -rf "$TMPDIR"' EXIT INT TERM

    info "Downloading ${ARCHIVE}..."
    http_get "$DOWNLOAD_URL" "${TMPDIR}/${ARCHIVE}" || \
        fatal "Failed to download ${DOWNLOAD_URL}"
    success "Downloaded successfully."

    CHECKSUMS_URL="https://github.com/${GITHUB_REPO}/releases/download/${TAG}/checksums.txt"
    info "Downloading checksums.txt..."
    if http_get "$CHECKSUMS_URL" "${TMPDIR}/checksums.txt"; then
        success "Downloaded checksums.txt."
        if command -v sha256sum >/dev/null 2>&1; then
            ACTUAL_SUM="$(sha256sum "${TMPDIR}/${ARCHIVE}" | awk '{print $1}')"
        elif command -v shasum >/dev/null 2>&1; then
            ACTUAL_SUM="$(shasum -a 256 "${TMPDIR}/${ARCHIVE}" | awk '{print $1}')"
        elif command -v sha256 >/dev/null 2>&1; then
            ACTUAL_SUM="$(sha256 -q "${TMPDIR}/${ARCHIVE}")"
        else
            ACTUAL_SUM=""
        fi
        EXPECTED_SUM="$(grep "${ARCHIVE}" "${TMPDIR}/checksums.txt" | awk '{print $1}')"
        if [ -z "$ACTUAL_SUM" ]; then
            warn "No SHA-256 tool found. Skipping verification."
        elif [ -z "$EXPECTED_SUM" ]; then
            warn "No checksum entry for ${ARCHIVE}. Skipping verification."
        elif [ "$ACTUAL_SUM" != "$EXPECTED_SUM" ]; then
            fatal "SHA256 mismatch for ${ARCHIVE}."
        else
            success "SHA256 checksum verified."
        fi
    else
        warn "Could not download checksums.txt. Skipping verification."
    fi

    info "Extracting archive..."
    tar -xzf "${TMPDIR}/${ARCHIVE}" -C "$TMPDIR" || fatal "Failed to extract archive."
    success "Extracted."

    if [ -f "${TMPDIR}/termd-${OS}-${ARCH}" ]; then
        BINARY_PATH="${TMPDIR}/termd-${OS}-${ARCH}"
    elif [ -f "${TMPDIR}/termd" ]; then
        BINARY_PATH="${TMPDIR}/termd"
    else
        BINARY_PATH="$(find "$TMPDIR" -name 'termd*' -type f ! -name '*.tar.gz' | head -1)"
        if [ -z "$BINARY_PATH" ]; then
            fatal "Could not find the termd binary in the archive."
        fi
    fi

    chmod +x "$BINARY_PATH"

    INSTALL_DIR="${TERMD_INSTALL_DIR:-/usr/local/bin}"
    info "Installing to ${INSTALL_DIR}..."

    if [ ! -d "$INSTALL_DIR" ]; then
        if [ "$(id -u)" -eq 0 ]; then
            mkdir -p "$INSTALL_DIR" || fatal "Failed to create ${INSTALL_DIR}."
        else
            sudo mkdir -p "$INSTALL_DIR" || fatal "Failed to create ${INSTALL_DIR}. Try sudo."
        fi
    fi

    if [ "$(id -u)" -eq 0 ]; then
        mv "$BINARY_PATH" "${INSTALL_DIR}/termd" || fatal "Failed to install binary."
    else
        sudo mv "$BINARY_PATH" "${INSTALL_DIR}/termd" || fatal "Failed to install binary. Try sudo."
    fi

    success "Installed termd to ${INSTALL_DIR}/termd"
}

verify() {
    info "Verifying installation..."
    INSTALL_DIR="${TERMD_INSTALL_DIR:-/usr/local/bin}"
    if command -v termd >/dev/null 2>&1; then
        VERSION_OUTPUT="$(termd --version 2>&1)" || true
        success "termd is ready: ${VERSION_OUTPUT}"
    elif [ -x "${INSTALL_DIR}/termd" ]; then
        VERSION_OUTPUT="$("${INSTALL_DIR}/termd" --version 2>&1)" || true
        success "termd is ready: ${VERSION_OUTPUT}"
        warn "${INSTALL_DIR} is not in PATH. Add:"
        printf "\n"
        info "export PATH=\"${INSTALL_DIR}:\$PATH\""
        printf "\n"
    else
        fatal "Installation could not be verified."
    fi
}

main() {
    setup_colors
    banner
    detect_os
    detect_arch
    detect_http_client
    printf "\n"
    fetch_latest_version
    download_and_install
    printf "\n"
    verify
    printf "\n"
    printf "${GREEN}${BOLD}  Done! Run 'termd README.md' to try it.${RESET}\n"
    printf "\n"
}

main
