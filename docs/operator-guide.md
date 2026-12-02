# LabPanel Operator Guide

[English README](../README.en.md) · [中文文档](README.md)

## Installation and Updates

Use the [installer](../install.sh) on a Linux host running systemd. The default installation directory is `/opt/LabPanel`, with the `lab-panel.service` unit and HTTP port `8080`. Choose a strong administrator password in the wizard. The installer prints the login credentials at the end; keep that output private.

For unattended installation without FRP, replace the example password and redirect input from `/dev/null`:

```bash
sudo env INSTALL_DIR=/opt/LabPanel PORT=8080 USE_FRP=n \
  ADMIN_USERNAME=admin ADMIN_PASSWORD='replace-with-a-strong-password' \
  bash install.sh </dev/null
```

Use `USE_FRP=y FRP_MODE=custom` to reuse an existing client, or `FRP_MODE=install` with `FRP_SERVER_ADDR`, `FRP_SERVER_PORT`, and `FRP_AUTH_TOKEN` to install one. The installer does not provision LXD, Docker, or NVIDIA drivers.

Check for updates in System Settings or run `./update.sh` from the installation directory as its owner. The updater supports fast-forward upgrades across versions. It builds in a separate worktree before stopping LabPanel, then switches the artifacts and checks the new version through the loopback address. If the switch fails, it attempts to restore the previous build. Keep tracked files clean. To preserve site-specific changes, place a `git diff --binary` patch named `labpanel-local.patch` in the Git common directory.

Set `GITHUB_PROXY=off` to disable the GitHub mirror prefix or specify a candidate such as `https://gh-proxy.com/`. Standard variables such as `HTTPS_PROXY` configure general outbound proxying. To diagnose a service failure, check `systemctl status lab-panel --no-pager` and `journalctl -u lab-panel -n 100 --no-pager`.

## Configuration

The installation directory holds `.env`; use [`.env.example`](../.env.example) for manual deployments. Do not replace an existing site's `.env` with the example. Relative paths resolve from the service's working directory.

| Settings | Purpose |
| --- | --- |
| `PORT`, `APP_LISTEN_ADDRESS`, `APP_TITLE` | Local HTTP port, bind address, and browser/header title. Leave the address blank for all interfaces, or use `127.0.0.1` for local proxy access. |
| `JWT_SECRET`, `ADMIN_USERNAME`, `ADMIN_HASHED_PASSWORD` | Use a strong random signing secret and a bcrypt password hash (`./LabPanel hash-password 'your-password'`). |
| `APP_SERVICE`, `APP_SYSTEMD_SCOPE`, `FRP_SERVICE` | Systemd service names and LabPanel's scope. |
| `TOML_PATH`, `FRPC_PATH` | FRP client configuration and executable paths. |
| `LXC_IMAGE`, `LXC_STORAGE_POOL`, `LXC_BACKUP_DIR`, `LXC_GROUPS_PATH` | LXD defaults, backups, and persistent group assignments. |
| `METRICS_DB_PATH`, `METRICS_RETENTION_DAYS` | Local SQLite history and retention. The default is 30 days; `0` disables automatic cleanup. |
| `DOCS_PATH`, `UPLOAD_PATH` | Panel-managed documents and uploads. The panel does not automatically import the repository guides. |

An old `ADMIN_PASSWORD` in `.env` is migrated to a hash on startup when possible. Keep runtime data and credentials out of Git. Back up the configuration, metrics database, group assignments, container archives, panel documents and uploads, and the active `frpc.toml` if applicable.

## LXD

Install and initialize LXD separately, then run `lxc version` and `lxc list` as the account running LabPanel. New and restored containers use the selected pool, then `LXC_STORAGE_POOL`, then LXD's default. If no root quota is set, LabPanel attempts a 200 GB default on supported pools. A `dir` pool needs project quotas enabled on ext4 or XFS; otherwise the panel warns that no default limit was applied.

Use **Container Configuration → Directory Mounts** to manage host bind mounts. You can copy a mount from another container on the same host and adjust the paths and access mode. Device names must be unique within the container, including inherited names. Host source directories must be within supported mounted filesystems under `/mnt`, `/media`, or `/srv` and must not use symlinks.

On hosts with NVIDIA GPUs, LabPanel attempts to expose all cards to new and restored containers, using legacy `nvidia.runtime` or CDI (`nvidia.com/gpu=all`) according to the host's LXD capabilities. Verify with `lxc exec my-container -- nvidia-smi -L`. If a newer LXD refuses a legacy backup during import, remove unsupported NVIDIA options on a compatible LXD and re-export; LabPanel does not rewrite the original archive.

Images need an OpenSSH server for password login. LabPanel waits for cloud-init if present, then validates the effective SSH configuration. If provisioning fails after creation or import, inspect the reported instance and failure stage before trying again.

## FRP

Configure `FRPC_PATH`, `TOML_PATH`, and `FRP_SERVICE` for the local client. Enable `[webServer]` on loopback in `frpc.toml` for reloads. See the [client configuration example](frp-public-access.md) for the TOML layout. The `frps` connection port, the FRP administration port, an individual public mapping, and LabPanel's `PORT` are independent.

For container SSH, create a TCP rule with local port `22` and an available public port such as `22222`. Bind the rule to a container in the default LXD project that uses managed-bridge IPv4 DHCP, or configure a manual target. Then connect with `ssh -p 22222 root@frps.example.com`. Prefer key-based authentication and restrict public access.

Existing rules keep their original targets. Review pending bindings manually. If an upgrade is blocked by enabled legacy standalone forwards, verify the replacement FRP entry point before disabling those rules on the old version. Preserve the legacy data file for rollback.

## Development

Run `go run .` from the project root and `pnpm install --frozen-lockfile` followed by `pnpm dev` in `frontend/`. Vite proxies `/api` to `http://localhost:8080` by default. From the project root, run `go test ./...` and `./build.sh` to test and build the Linux binary and `frontend/dist/` assets. Do not build over a live deployment; use the update workflow above.
