export type Device = {
  Name: string;
  Mount: string;
  Model: string;
  Source: string;
  FS: string;
  Speed: string;
  Interface: string;
  Health: string;
  Encryption: string;
  Total: number;
  Used: number;
  Free: number;
  ReadOnly: boolean;
};
export type Config = {
  Target: string;
  Mode: string;
  Pattern: string;
  Size: number;
  Block: number;
  Threads: number;
  Queue: number;
  Iterations: number;
  ReadPercent: number;
  Seconds: number;
  Direct: boolean;
  Durable: boolean;
  Compressible: boolean;
  Verify: boolean;
};
export type Profile = {
  Name: string;
  Target: string;
  KeyFile: string;
  KnownHosts: string;
  HasSecret: boolean;
};
export type SSHSettings = {
  Hosts: Profile[];
  DefaultKey: string;
  ConfigPath: string;
};
export type Sample = {
  Phase?: "read" | "write";
  FinishedWrite?: number;
  Seconds: number;
  Read: number;
  Write: number;
  IOPS: number;
  Latency: number;
  Progress: number;
  CPU: number | null;
  Memory: number | null;
  Network: number | null;
  Temperature: number | null;
};
export type Session = {
  ID: number;
  Started: string;
  Config: Config;
  Scope: string;
  Status: string;
  Error: string;
  Verified: boolean;
  Summary: {
    Seconds: number;
    Read: number;
    Write: number;
    IOPS: number;
    P50: number;
    P95: number;
    P99: number;
    Mean: number;
    Min: number;
    Max: number;
  };
  Samples: Sample[] | null;
};
export interface API {
  Devices(): Promise<Device[]>;
  History(): Promise<Session[]>;
  Session(id: number): Promise<Session>;
  DeleteSessions(ids: number[]): Promise<boolean>;
  DeleteExportedReport(): Promise<string>;
  CheckHost(target: string): Promise<void>;
  SSHSettings(path: string): Promise<SSHSettings>;
  BrowseSSHFile(
    kind: "key" | "known_hosts" | "config",
    current: string,
  ): Promise<string>;
  UpdateSSHFiles(p: Profile): Promise<void>;
  Profiles(): Promise<Profile[]>;
  SaveProfile(p: Profile, s: string): Promise<void>;
  RemoveProfile(n: string): Promise<void>;
  Browse(): Promise<string>;
  Home(): Promise<string>;
  Start(c: Config): Promise<void>;
  Pause(on: boolean): Promise<void>;
  Cancel(): Promise<void>;
  Export(id: number, format: string): Promise<string>;
}
declare global {
  interface Window {
    go?: { main: { App: API } };
    runtime?: {
      EventsOn: (n: string, fn: (...v: any[]) => void) => () => void;
    };
  }
}
export const api = () => {
  const a = window.go?.main.App;
  if (!a) throw Error("Open Disk Flow desktop to access the local engine.");
  return a;
};
export const defaults: Config = {
  Target: "",
  Mode: "sequential",
  Pattern: "write-read",
  Size: 1024 ** 3,
  Block: 4 * 1024 ** 2,
  Threads: 1,
  Queue: 1,
  Iterations: 1,
  ReadPercent: 50,
  Seconds: 0,
  Direct: true,
  Durable: false,
  Compressible: false,
  Verify: false,
};
export function bytes(n: number) {
  if (!n) return "0 B";
  const i = Math.min(4, Math.floor(Math.log(n) / Math.log(1024)));
  return (
    (n / 1024 ** i).toLocaleString(undefined, { maximumFractionDigits: 1 }) +
    " " +
    ["B", "KiB", "MiB", "GiB", "TiB"][i]
  );
}
export const number = (n: number | undefined, p = 1) =>
  n == null ? "—" : n.toLocaleString(undefined, { maximumFractionDigits: p });
