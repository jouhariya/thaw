# Changelog

What changed in each version of Thaw, newest first. Until 0.1.4 it was called CPUeater.

## 0.2.0 - 2026-12-31

### Changed

- **CPUeater is now called Thaw.** An app that hits its CPU limit is frozen, and this tool finds it and tells you how to thaw it. It works as before, under new names:

| | Before | Now |
|---|---|---|
| Command | `CPUeater` | `thaw` |
| Repository | `github.com/jouhariya/CPUeater` | `github.com/jouhariya/thaw` |
| Webhook setting | `CPUEATER_WEBHOOK` | `THAW_WEBHOOK` |
| Background service | `cpueater` | `thaw` |

If CPUeater runs in the background, run `CPUeater stop` first. Otherwise both send alerts. Then run `thaw start` and give it the webhook address again.

## 0.1.4 - 2026-12-31

Version 0.1.3 was never released. Its first test on a real Kubernetes cluster found a throttled pod that the tool missed, and that is fixed here.

### Added

- **Older servers.** Scans and alerts now also work with cgroup v1, which Ubuntu 20.04 and Amazon Linux 2 use. Before, the table stayed empty there.
- **Tested on Kubernetes.** On every push, a throttled pod runs in a real cluster and has to be found by name on the node.
- A pod that has a limit of its own, while its containers have none, is listed as `pod` and the start of its id.
- Inside a pod, the tool says what it can't see from there.

### Changed

- A throttled pod is shown once. Kubernetes sets the same limit on a pod and on its container, which gave two rows for one problem.
- If there is nothing to watch, the tool says so instead of printing an empty table.

### Fixed

- The row of a container now includes throttling that the kernel counted only on the pod around it. It could show 0% while the app was frozen in a third of its periods.

## 0.1.2 - 2026-12-22

### Added

- **Alerts.** `CPUeater watch` keeps watching, and tells you when an app starts being throttled and when it is fixed. It waits for two bad scans in a row, so short peaks stay quiet.
- **Slack, Microsoft Teams, Discord, Mattermost** and other tools that accept webhooks. Set `CPUEATER_WEBHOOK` to the address you get from them.
- **Runs in the background.** `CPUeater start` runs it as a systemd service that comes back after a crash or a reboot. `CPUeater stop` ends it.
- **`run.sh`** runs CPUeater without installing anything.
- `CPUeater help` lists all commands.
- A banner in the README.

### Changed

- The download is now about 7 MB, up from 2.5 MB. Sending alerts needs more of the Go library.

### Security

- The webhook address is saved in a file that only its owner can read, and never appears in a log or an error message.

## 0.1.1 - 2026-12-22

### Changed

- The project moved to `github.com/jouhariya/CPUeater`. Use this address with `go install`.

## 0.1.0 - 2026-12-22

First release.

- Scan every service, container and desktop app on a Linux machine with cgroup v2.
- Explain why an app is throttled: limit too low, short bursts or too many threads.
- Suggest a fix for each cause.
- `eat` creates throttling on purpose, and `bench` measures p50 and p99.
- Downloads for Intel/AMD and ARM.
