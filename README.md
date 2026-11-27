# Disk Flow

**Measure everything. Bottleneck nothing.**

Disk Flow benchmarks directories and file transfers on macOS and Linux. Its Wails desktop app and standalone Go CLI share the same engine, connection profiles and SQLite session history.

## Build and run

Use the Go version in `go.mod`, Node.js 24.12 or newer, npm, and Wails CLI v2.13.0. Install Xcode Command Line Tools on macOS. On Ubuntu 24.04 install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`. The Linux desktop build uses WebKitGTK 4.1. The CLI builds independently of the web frontend and system webview.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
make cli
./bin/diskflow devices list
./rebuild.sh
```

The script asks which build you want. On macOS, choose universal (default), Apple Silicon or Intel. On Linux, choose AMD64 or ARM64. Building for another Linux architecture requires the matching C compiler and GTK/WebKit development libraries. After a successful build, enter `s` to launch it or press Enter to finish. The macOS bundle is `cmd/desktop/build/bin/Disk Flow.app`.

## First measurement

Open Benchmark Studio, choose a writable directory and click **Run default test**. Disk Flow writes one 1 GiB temporary file sequentially in 4 MiB blocks, flushes it, then reads it back with OS cache bypass enabled. Each rate uses its own phase duration. The write rate includes the final flush. Device or server caches can still affect the result. **Customize settings** opens the individual controls. Live Performance displays incoming samples. History & Reports opens individual sessions and exports JSON, CSV or HTML. Comparison Lab opens with the latest completed run and lists sessions by start time, newest first. Collapse **Session history** to keep the synchronized charts in view. Disk Flow remembers the panel preference.

```sh
./bin/diskflow bench --target "$HOME" --size 100MB --block-size 1MB --verify
./bin/diskflow bench --target /Volumes/RAID --size 10GB --direction read
./bin/diskflow bench --target /mnt/nas --size 5GB --mode sequential
./bin/diskflow bench --target /mnt/storage --mode random --block-size 4KB --threads 8
./bin/diskflow bench --target /mnt/storage --direct --sync --duration 60s
./bin/diskflow bench --target /mnt/storage --mode mixed --read-percent 70 --iterations 3
./bin/diskflow bench --target /mnt/storage --mode small-files
./bin/diskflow history
./bin/diskflow compare --sessions 1,2,3
./bin/diskflow report --session 1 --format html > session-1.html
```

Use `--json` on list, history, compare and benchmark commands. Progress goes to stderr. Ctrl-C cancels a run and waits for cleanup. `diskflow bench --help` lists all configuration flags. CLI size suffixes KB, MB and GB use binary multiples, as do KiB, MiB and GiB. A bare integer is bytes.

## Connection methods

| Target | Measurement | Prerequisites |
| --- | --- | --- |
| Local directory | Host filesystem I/O | Writable directory |
| Mounted SMB or NFS path | I/O through the OS filesystem client | A share already mounted by the OS |
| `smb://user@server/share/folder` | End-to-end SMB2/3 file transfer | NTLM credentials and writable share |
| `sftp://user@server/data` | End-to-end SFTP transfer | Trusted SSH host and server support for statvfs |
| `ssh://user@server/data` | Disk benchmark executed on the remote machine | Matching Disk Flow CLI in the remote noninteractive shell's PATH |
| `iperf3://server:5201` | Network throughput | Local iperf3 client and an iperf3 server |

Use Connection Manager to save profiles and search configured hosts and profiles by name or address. **Comprobar** makes one TCP connection to the selected remote service and displays the result with a timestamp. Searching and opening the manager do not initiate checks. The manager opens `~/.ssh/config` by default. **Elegir config** selects another local OpenSSH file and remembers it for the next visit. Choose **Create profile** on a host to import its address, user, port, first IdentityFile and single UserKnownHostsFile. You can set the remote directory before saving. Disk Flow applies matching Host defaults to concrete aliases. Import skips jump hosts and proxies and does not process Include or Match directives.

```sh
diskflow connections discover
diskflow connections add --name lab --target sftp://analyst@nas/data --key ~/.ssh/id_ed25519
diskflow bench --target @lab --size 1GB
diskflow connections list --json
diskflow connections remove lab
```

Use **Elegir** next to **SSH private key path** to select a private key. **Edit SSH files** updates the file paths on a saved SSH or SFTP profile. An empty key path looks for `id_ed25519`, `id_ecdsa` or `id_rsa` in `~/.ssh` in that order. An available SSH agent can also authenticate.

The SSH client verifies the server against `~/.ssh/known_hosts` or the profile's known-hosts file. If verification fails, compare the presented SHA-256 fingerprint with the one obtained from the server console or its administrator before updating the trust file. A host key error occurs before user authentication and SFTP startup. Passwords and encrypted-key passphrases use macOS Keychain or Linux Secret Service. A headless Linux machine can use an SSH agent or a readable key. For CLI password enrollment, pipe the secret into `connections add --password-stdin`. The app rejects passwords embedded in target URLs.

For a comparison across interfaces, run the same configuration against the local Thunderbolt path, SMB profile, mounted NFS directory and SFTP profile. Identify the backing device yourself. Select the resulting sessions in Comparison Lab. Record server load and cache state when interpreting the result.

## How to interpret the numbers

- A file-size run issues a working set's worth of operations per iteration across all workers. Each worker owns separate files. Concurrent mode defaults to four workers in the CLI. Small-file mode uses one file per block and times open, transfer and close. Sustained mode defaults to 60 seconds per iteration. A duration repeats operations within the selected working set.
- Sequential operations advance through each file. Random and mixed workloads select offsets with replacement. Read benchmarks initialize real data before the clock starts. Mixed runs choose read or write according to the configured probability.
- Buffered writes measure completion at the filesystem API. Direct mode requests `F_NOCACHE` on macOS or `O_DIRECT` on Linux. Direct file offsets, lengths and memory addresses are 4096-byte aligned. A rejected open or I/O request fails the session. The application never retries a rejected direct request in buffered mode.
- `--sync` includes a sync call after every completed write. SFTP requires the server's fsync extension for this option. Device firmware, server caches and physical power-loss guarantees remain properties of the underlying system.
- Latency measures each I/O operation and includes any requested sync. P50, P95 and P99 use a bounded histogram with 16 subdivisions per power of two. Read/write rates use actual completed bytes over aggregate elapsed time. Workload scheduling and payload generation contribute to that elapsed time. Samples use a monotonic clock. Long sessions retain the most recent 4096 samples plus whole-session summary statistics.
- Incompressible mode generates a per-run AES counter stream keyed by logical block address. Compressible mode writes zeros. Files are populated with actual writes. Storage compression, deduplication and zero detection can change physical allocation. SHA-256 verification rereads logical contents after measurement. Buffered reads can benefit from the OS cache, including pages populated during preparation.
- These transports perform synchronous operations with queue depth one per worker. Increase workers for more outstanding operations. Native SFTP and SMB explicitly reject direct mode. Pause applies to measured file operations at operation boundaries. SSH worker and iperf3 sessions support cancellation.
- CPU and memory are host-wide percentages. Network utilization is aggregate interface traffic in MiB/s. SMART temperature needs a resolvable local disk, readable sensor and `smartctl`. Missing sensors return null. The iperf3 integration reports transfer intervals after the external client completes. Disk latency and IOPS do not apply to network-only tests.

## Data and verification

In **History & Reports**, delete an individual session or use **Clear history** to remove the sessions listed when you clicked. Each action asks for confirmation. To remove an exported file, use **Delete exported report**, choose the JSON, CSV or HTML report and confirm its full path.

Sessions and profiles live in `sessions.sqlite3` under the operating system user configuration directory in `Disk Flow`. Set `DISKFLOW_HOME` to isolate an installation or test. Every workload requires a directory, checks space, creates an exclusive random workspace and removes the files it created. Cleanup errors are reported. An abrupt power loss or forced process kill can leave a scratch directory behind.

```sh
make test smoke
```

The tests cover workload accounting, data verification, capacity checks, direct I/O, cancellation, preserving existing files, credentialed SSH/SFTP transport, host-key mismatch and reports. The loopback network test runs when iperf3 is installed. CI provisions a temporary Samba share on Linux. The workflow builds native CLI and desktop artifacts for macOS and Linux on ARM64 and AMD64.

[Architecture](docs/architecture.md) · [Implementation and verification record](docs/verification.md)
