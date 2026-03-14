#!/usr/bin/env bash# Uninstall DOIP Approval Server user servicesset -euo pipefail# Installation pathsBIN_DIR="${HOME}/.local/bin"CONFIG_DIR="${HOME}/.config/doip-approval-server"SYSTEMD_DIR="${HOME}/.config/systemd/user"echo "Uninstalling DOIP Approval Server..."# Stop and disable serviceif command -v systemctl &> /dev/null; then
    systemctl --user disable --now doip-approval-server.service 2>/dev/null || true
fi# Remove service file
if [ -f "$SYSTEMD_DIR/doip-approval-server.service" ]; then
    echo "Removing service file..."
    rm -f "$SYSTEMD_DIR/doip-approval-server.service"
    systemctl --user daemon-reload 2>/dev/null || true
fi# Ask about config removal
if [ -d "$CONFIG_DIR" ]; then
    read -p "Remove config directory ($CONFIG_DIR)? [y/N] " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        echo "Removing config directory..."
        rm -rf "$CONFIG_DIR"
    fi
fi# Remove binaryif [ -f "$BIN_DIR/doip-approval-server" ]; then
    echo "Removing binary..."
    rm -f "$BIN_DIR/doip-approval-server"
fiecho "Uninstall complete."
