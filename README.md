# DOIP Approval Server

A lightweight Go server for managing DOIP (Discovery over IP) approval requests. The server validates incoming approval requests against a configurable set of strict fields via WebSocket and provides an admin HTTP API to manage those fields dynamically.

## Features

- WebSocket endpoint (`/approval` or `/ws`) for real-time approval validation
- Admin HTTP API (`/admin/strict-fields`) to get/set strict fields
- Dynamic reloading of strict fields from a JSON config file without restart
- Optional static file serving for a GUI
- Systemd user service support for background operation

## Building

Requires Go 1.20+.

```bash
go build -o doip-approval-server ./cmd/doip-approval-server
```

## Configuration

Strict fields are metadata fields that must be present and non-empty in approval requests. The allowed fields are:

- `connection_id`
- `client_region`
- `destination`
- `network_protocol`
- `timestamp`
- `daemon_version`
- `daemon_platform`

### JSON Config File

Example `config.json`:

```json
{
  "strict_fields": ["connection_id", "timestamp"]
}
```

If a config file is provided via the `-config` flag, the server will:
- Load the strict fields from it at startup (overrides the `-strict` flag)
- Watch the file for changes and dynamically update strict fields when modified
- Log updates

### Command-Line Flags

- `-ws-port`: WebSocket listen address (default `:8443`)
- `-admin-port`: Admin HTTP API listen address (default `:8080`)
- `-strict`: Comma-separated initial strict fields (e.g., `-strict connection_id,timestamp`)
- `-gui-dir`: Directory containing static GUI files (served at `/`)
- `-config`: Path to JSON config file for dynamic strict fields

If both `-strict` and `-config` are provided, the config file takes precedence for the initial set and subsequent changes.

## Running Manually

```bash
./doip-approval-server -config ./config.json -admin-port :8080 -ws-port :8443
```

## Installing as a User Service

The repository includes a systemd user service setup.

1. Build the binary:

   ```bash
   go build -o doip-approval-server ./cmd/doip-approval-server
   ```

2. Run the installer:

   ```bash
   cd deployment
   ./install.sh
   ```

   This will:
   - Copy the binary to `~/.local/bin/`
   - Create `~/.config/doip-approval-server/config.json` from the example (if not existing)
   - Install the systemd user unit to `~/.config/systemd/user/`
   - Enable the service to start on login

3. Start the service:

   ```bash
   systemctl --user start doip-approval-server
   ```

4. Check status:

   ```bash
   systemctl --user status doip-approval-server
   ```

5. View logs:

   ```bash
   journalctl --user-unit doip-approval-server -f
   ```

### Enabling Lingering (Optional)

If you want the service to start even when you're not logged in, enable lingering for your user:

```bash
sudo loginctl enable-linger $USER
```

## Admin API

- `GET /admin/strict-fields` – returns current strict fields
- `POST /admin/strict-fields` – set new strict fields (body: `{"strict_fields": ["field1","field2"]}`)

All fields must be from the allowed list; otherwise a `400 Bad Request` is returned.

## WebSocket Protocol

Connect to `ws://localhost:8443/approval` (or `ws://localhost:8443/ws`). Send JSON messages conforming to the approval request:

```json
{
  "connection_id": "abc123",
  "client_region": "us",
  "destination": "example.com:443",
  "network_protocol": "tcp",
  "timestamp": "2025-01-01T12:00:00Z",
  "daemon_version": "1.0.0",
  "daemon_platform": "linux"
}
```

The server responds with:

```json
{
  "approved": true,
  "strict_fields": ["connection_id", "timestamp"],
  "missing_strict": []
}
```

If any strict fields are missing or empty, `approved` will be `false` and `missing_strict` lists them.

## Uninstalling

Run `deployment/uninstall.sh`. It will stop and disable the service, remove the service file, and optionally remove the config and binary.
