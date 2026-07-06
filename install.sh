#!/bin/sh
# jobapi-mcp installer.
# Served at https://jobapi.in/install.sh — keep in sync with the copy in the
# github.com/3sky/jobapi-mcp repo. Downloads the latest GoReleaser tar.gz archive.
set -e

REPO="3sky/jobapi-mcp"
BINARY="jobapi-mcp"
INSTALL_DIR="/usr/local/bin"

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
    x86_64)        ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

# GoReleaser archive name: {project}_{os}_{arch}.tar.gz (no version in the name),
# so the "latest" download URL resolves without an API call.
TARBALL="${BINARY}_${OS}_${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/latest/download/${TARBALL}"

echo "Downloading ${BINARY} (${OS}/${ARCH})..."
curl -fsSL "$URL" -o "/tmp/${TARBALL}"
tar -xzf "/tmp/${TARBALL}" -C /tmp "${BINARY}"
rm "/tmp/${TARBALL}"

if [ -w "$INSTALL_DIR" ]; then
    mv "/tmp/${BINARY}" "${INSTALL_DIR}/${BINARY}"
else
    echo "${INSTALL_DIR} is not writable — using sudo (you may be prompted for your password)."
    sudo mv "/tmp/${BINARY}" "${INSTALL_DIR}/${BINARY}"
fi

echo "Installed: $(${BINARY} --version)"
