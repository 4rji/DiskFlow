# Disk Flow architecture

The Go CLI and Wails desktop shell share an application service. The service validates requests, resolves a transport, runs one cancellable benchmark, samples host counters and records the result in SQLite. The engine depends on file and storage interfaces. It has no dependency on React, Wails, SQLite or credential storage.

Local directories and mounted network shares use operating-system file calls. SFTP and SMB adapters implement the same exclusive workspace contract. SSH execution starts an installed diskflow CLI on the remote machine. An iperf3 client measures network throughput separately. Profiles hold connection metadata and reference secrets in Keychain or Secret Service. SSH host identity comes from OpenSSH known_hosts.

Each run owns a unique directory. Each worker owns its files. Capacity checks precede file creation. Preparation, verification and cleanup are separate from measurement. Direct flags must succeed at open time. The engine aggregates completions across workers using wall-clock elapsed time. Pause gates stop work at operation boundaries. A terminal event follows cleanup and persistence.

The React shell consumes binding calls and Wails events. ECharts displays measured samples. SQLite holds session configurations, summaries and sample histories for reports and comparisons.

## Build baseline

Use Wails v2 with an embedded Vite build. The build host needs Xcode command line tools on macOS or GTK3 and WebKitGTK development headers on Linux. Linux distributions with WebKitGTK 4.1 use the webkit2_41 build tag. Module and npm lockfiles record the resolved dependencies.

## Implementation progress

Track verified commands and platform coverage in verification.md.
