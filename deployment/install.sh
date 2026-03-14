#!/usr/bin/env bash
# Install DOIP Approval Server as a user systemd service

set -euo pipefail

# Get script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Installation paths
BIN_DIR="${HOME}/.local/bin"
CONFIG_DIR="${HOME}/.config/doip-approval-server"
SYSTEMD_DIR="${HOME}/.config/systemd/user"

echo "Installing DOIP Approval Server..."

# Create directories
mkdir -p "$BIN_DIR" "$CONFIG_DIR" "$SYSTEMD_DIR"

# Check for binary
BINARY_SOURCE="${PROJECT_ROOT}/doip-approval-server"
if [ ! -f "$BINARY_SOURCE" ]; then
    echo "Error: Binary not found at $BINARY_SOURCE"
    echo "Please run 'go build -o doip-approval-server ./cmd/doip-approval-server' first."
    exit 1
fi

# Copy binary
echo "Installing binary to $BIN_DIR"
cp "$BINARY_SOURCE" "$BIN_DIR/"

# Install config if not exists
if [ ! -f "$CONFIG_DIR/config.json" ]; then
    echo "Installing default config to $CONFIG_DIR/config.json"
    cp "$SCRIPT_DIR/config.json.example" "$CONFIG_DIR/config.json"
else
    echo "Config already exists at $CONFIG_DIR/config.json, skipping."
fi

# Install systemd service
echo "Installing systemd user service to $SYSTEMD_DIR"
cp "$SCRIPT_DIR/doip-approval-server.service" "$SYSTEMD_DIR/"

# Reload systemd daemon and enable service
echo "Reloading systemd daemon and enabling service..."
if command -v systemctl &> /dev/null; then
    systemctl --user daemon-reload
    systemctl --user enable doip-approval-server.service
    echo ""
    echo "Installation complete!"
    echo "To start the service now: systemctl --user start doip-approval-server"
    echo "To check status: systemctl --user status doip-approval-server"
    echo ""
    echo "Note: If systemd user services are not running, you may need to start the user instance:"
    echo "  systemctl --user import-environment"
    echo "Or enable lingering for your user: sudo loginctl enable-linger $USER"
else
    echo "Warning: systemctl not found. Please manually install the service."
fi
