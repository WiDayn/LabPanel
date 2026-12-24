# LabPanel

**A lightweight control panel for lab GPU servers and self-hosted Linux machines.**

[中文](README.md) · [Quick Start](#quick-start) · [Documentation](docs/README.md)

Which container is using the GPU? Will its SSH mapping still work after a reboot? LabPanel puts host metrics, containers, and FRP in one web interface so you can answer these questions and act without switching between tools.

## Highlights

| Task | What LabPanel does |
| --- | --- |
| Trace resource usage | Follow CPU, memory, network, and NVIDIA GPU metrics. See which containers own the processes you are investigating. Historical metrics are stored locally in SQLite. |
| Manage containers | Create, group, back up, and restore LXD containers. Manage storage pools and directory mounts, or manage Docker containers and local images on a host with Docker configured. |
| Manage public access | Manage `frpc` and TCP/UDP rules. Bind a rule to an eligible LXD container or keep a manually configured target. |
| Maintain the panel | Check for updates in System Settings and keep Markdown runbooks in the panel. |

## Quick Start

On a Linux host running systemd, download and review the installer, then run it:

```bash
curl -fsSL https://raw.githubusercontent.com/WiDayn/LabPanel/main/install.sh -o install.sh
sudo bash install.sh
```

Set an administrator password and listen port in the wizard, then open the address printed at the end (port `8080` by default). FRP is optional. LXD, Docker, and NVIDIA features require their respective host-side components.

| Learn about | Guide |
| --- | --- |
| Unattended installation and updates | [Installation and Updates](docs/operator-guide.md#installation-and-updates) |
| Login, data paths, and retention | [Configuration](docs/operator-guide.md#configuration) |
| LXD provisioning, GPU access, and mounts | [LXD](docs/operator-guide.md#lxd) |
| Public SSH and container bindings | [FRP](docs/operator-guide.md#frp) |
| Running and testing locally | [Development](docs/operator-guide.md#development) |

Built with Go, Vue 3, and Apache ECharts. See the [documentation index](docs/README.md) for all guides.

## TODO

- [ ] Show a progress bar for version updates.
- [ ] Add a plugin system for custom integrations such as IPMI.
- [x] Register experiments from LXD containers, report stage progress, and link runs to GPU and process monitoring.
- [ ] Disk usage monitoring and storage pool management.
