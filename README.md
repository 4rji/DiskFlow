# Disk Flow

Measure storage and network performance on macOS and Linux. **Measure everything. Bottleneck nothing.**

## Mission Control

![Mission Control showing mounted volumes, free space and the last throughput trace](screnshots/mission-control.png)

Check mounted volumes, free space, active benchmarks and the latest throughput trace. Select a volume to inspect it.

## Benchmark Studio

![Benchmark Studio with write-then-read selected and presets for working set, block size and workers](screnshots/benchmark-studio.png)

Choose a target and click **Run default test**. On a local drive, it writes, flushes and reads back a 1 GiB temporary file with OS cache bypass. Customize the workload, block size or worker count for a different test.

## Live Performance

![Live Performance during the read pass, with read throughput, write average, IOPS and latency](screnshots/live-performance.png)

Follow throughput, IOPS, latency and host utilization as the test runs. During the read pass shown here, **Read** updates live and **Write average** keeps the result from the completed write pass.

## Comparison Lab

![Comparison Lab with session history above synchronized read and write charts](screnshots/comparison-lab.png)

Select recent runs to compare drives or protocols on synchronized charts. Collapse the history table to give the charts more room.

## Connection Manager

![Connection Manager with a searchable list of anonymized SSH hosts and individual status controls](screnshots/connection-manager.png)

Import hosts from your SSH config or save a connection profile with its own private key. Use **Check** to test a service port on demand.

## History & Reports

![History and Reports showing a completed session, its configuration, latency percentiles and export controls](screnshots/history-and-reports.png)

Inspect a session’s settings and latency percentiles, then export to JSON, CSV or HTML. You can also delete a session, clear history or remove an exported report.

*Identifiers are anonymized and field hints are translated into English for this guide.*

## Features

- Sequential, random, mixed, sustained and small-file workloads with optional SHA-256 verification.
- Local drives, mounted SMB/NFS shares and native SMB/SFTP transfers. SSH worker mode measures storage on the remote host. Optional iperf3 measures network throughput.
- A desktop app and standalone CLI share the same benchmark engine and SQLite history.

## Installation

Download the artifact for your OS and CPU from a successful GitHub Actions build, extract both archives and open **Disk Flow**. Builds target Apple Silicon, Intel Macs, and Linux on ARM64 or AMD64.

For a source build, use Go 1.27.3, Node.js 24.12 or newer, npm and Make. Install Xcode Command Line Tools on macOS. On Ubuntu 24.04, install `build-essential`, `pkg-config`, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`. Add Go’s binary directory to your `PATH`, then run these commands from the repository root.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
./rebuild.sh
```

The build script asks for the target architecture and offers to launch the app. For the CLI alone, run `make cli`.
