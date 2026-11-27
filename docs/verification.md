# Implementation and verification

Development host: Apple Silicon, Go 1.27.3, Node 26.12.1, Wails v2.13.0. The npm lockfile resolves React 19.3.1, ECharts 6.1.0, Tailwind CSS 4.3.5, TypeScript 7.0.2 and Vite 8.4.0. The module version matches the installed Wails v2 CLI. The desktop package embeds the production frontend. [Wails application development](https://wails.io/docs/guides/application-development/)

| Phase | Implemented | Verification |
| --- | --- | --- |
| Engine and CLI | Sequential, random, mixed, concurrent, sustained and small-file workloads, direct I/O, per-write sync, verification and cancellation | Real temporary-file tests cover both directions, multiple workers, short final blocks, aligned direct I/O and preservation of an existing file. A mixed direct + sync run completed and passed SHA-256 verification on macOS. |
| Discovery | Mounted volumes, capacity, interface, encryption, optional SMART fields, configured SSH endpoints | The local machine reported its APFS volumes and an external USB exFAT volume. Discovery was read-only. Linux discovery compiled for both architectures. |
| Desktop | Six sections, folder picker, native save dialog, configuration, live graphs and profile management | TypeScript checked, Vite bundled and the native app launched. Automated control of the native window was unavailable, so the full interactive workflow was not verified. |
| Remote providers | Native SFTP and SMB, mounted shares, remote SSH worker and optional iperf3 | Loopback SSH and SFTP used real host keys and file transfers. Unknown host-key rejection, unsupported SFTP sync, remote cleanup and an iperf3 server were tested. A native SMB run against an isolated Samba 4.25.1 share passed per-write sync, SHA-256 verification and cleanup. The share contained zero files afterward. Linux CI also provisions a disposable share. |
| Telemetry | CPU, memory, network counters and optional SMART disk temperature | Measured samples exported on macOS. Missing counters and sensors are nullable. Hardware temperature needs an accessible SMART-capable device. |
| History and reports | SQLite metadata and samples, named profiles, session comparisons and JSON/CSV/HTML export | CLI smoke test created two sessions, inspected data and byte counts, compared sessions, exported reports and checked scratch-file cleanup. |
| Packaging and automation | Go race tests and native build matrix | Universal macOS desktop bundle built and signature verified. Standalone CLI built for all four requested OS/architecture combinations. |

## Local checks

```sh
make test smoke
go vet ./...
make desktop WAILS_FLAGS='-platform darwin/universal'
codesign --verify --deep --strict 'cmd/desktop/build/bin/Disk Flow.app'
```

## Remaining validation

The Linux GUI and Linux direct-I/O runtime need a native Linux run. The CI definition covers both Linux architectures, macOS Intel and Apple Silicon. A completed hosted CI run is still outstanding. End-to-end checks against independent SMB/NFS appliances, RAID hardware, SMART-enabled media and keychain-backed password enrollment require those environments.
