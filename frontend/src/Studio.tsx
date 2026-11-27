import { useState } from "react";
import { FolderOpen, Play, SlidersHorizontal } from "lucide-react";
import { api, bytes, type Config, type Device, type Profile } from "./model";
export function Field({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <label className="field">
      <span>{title}</span>
      {children}
    </label>
  );
}
export function Studio({
  c,
  set,
  devices,
  profiles,
  start,
  busy,
  error,
}: {
  c: Config;
  set: (c: Config) => void;
  devices: Device[];
  profiles: Profile[];
  start: () => void;
  busy: boolean;
  error: (e: unknown) => void;
}) {
  const [method, M] = useState(
    c.Target.startsWith("@")
      ? "profile"
      : c.Target.includes("://")
        ? c.Target.split("://")[0]
        : "path",
  );
  const [advanced, A] = useState(false);
  const put = <K extends keyof Config>(k: K, v: Config[K]) =>
    set({ ...c, [k]: v });
  const sizes = (k: "Size" | "Block", values: number[]) => (
    <Field title={k === "Size" ? "Working set" : "Block size"}>
      <input
        type="number"
        min="1"
        list={k}
        value={c[k]}
        onChange={(e) => put(k, Number(e.target.value))}
      />
      <datalist id={k}>
        {values.map((v) => (
          <option key={v} value={v}>
            {bytes(v)}
          </option>
        ))}
      </datalist>
      <small>{bytes(c[k])} · enter bytes or choose a preset</small>
    </Field>
  );
  const numeric = (
    k: "Threads" | "Iterations" | "Queue" | "Seconds" | "ReadPercent",
    name: string,
    min: number,
    max: number,
  ) => (
    <Field title={name}>
      <input
        type="number"
        min={min}
        max={max}
        value={c[k]}
        onChange={(e) => put(k, Number(e.target.value))}
      />
    </Field>
  );
  return (
    <form
      className="panel form"
      onSubmit={(e) => {
        e.preventDefault();
        start();
      }}
    >
      <h2>Configure benchmark</h2>
      <div className="fields">
        <Field title="Connection method">
          <select
            value={method}
            onChange={(e) => {
              const v = e.target.value;
              M(v);
              put(
                "Target",
                v === "path"
                  ? ""
                  : v === "profile"
                    ? profiles[0]
                      ? "@" + profiles[0].Name
                      : ""
                    : v + "://",
              );
            }}
          >
            {[
              ["path", "Local or mounted filesystem"],
              ["profile", "Saved connection"],
              ["sftp", "SFTP transfer"],
              ["smb", "Native SMB"],
              ["ssh", "Remote disk over SSH"],
              ["iperf3", "Network only · iperf3"],
            ].map(([v, n]) => (
              <option value={v} key={v}>
                {n}
              </option>
            ))}
          </select>
        </Field>
        <Field title="Target">
          {method === "profile" ? (
            <select
              required
              value={c.Target}
              onChange={(e) => put("Target", e.target.value)}
            >
              <option value="">Select a profile</option>
              {profiles.map((p) => (
                <option key={p.Name} value={"@" + p.Name}>
                  {p.Name}
                </option>
              ))}
            </select>
          ) : (
            <div className="inputrow">
              <input
                required
                list="paths"
                value={c.Target}
                placeholder={
                  method === "path"
                    ? "/path/to/storage"
                    : "protocol://user@host/path"
                }
                onChange={(e) => put("Target", e.target.value)}
              />
              <datalist id="paths">
                {devices
                  .filter((d) => !d.ReadOnly)
                  .map((d) => (
                    <option key={d.Mount} value={d.Mount}>
                      {d.Name}
                    </option>
                  ))}
              </datalist>
              {method === "path" && (
                <button
                  type="button"
                  title="Choose directory"
                  onClick={async () => {
                    try {
                      const path = await api().Browse();
                      if (path) put("Target", path);
                    } catch (e) {
                      error(e);
                    }
                  }}
                >
                  <FolderOpen size={17} />
                </button>
              )}
            </div>
          )}
        </Field>
        <Field title="Workload">
          <select
            value={c.Mode}
            onChange={(e) => {
              const Mode = e.target.value;
              set({
                ...c,
                Mode,
                Threads:
                  Mode === "concurrent" ? Math.max(c.Threads, 4) : c.Threads,
                Seconds: Mode === "sustained" ? c.Seconds || 60 : c.Seconds,
                Block: Mode === "small-files" ? 4096 : c.Block,
                Size: Mode === "small-files" ? 1 << 20 : c.Size,
              });
            }}
          >
            {[
              "sequential",
              "random",
              "mixed",
              "sustained",
              "concurrent",
              "small-files",
            ].map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
        </Field>
        <Field title="Direction">
          <select
            value={c.Pattern}
            disabled={c.Mode === "mixed"}
            onChange={(e) => put("Pattern", e.target.value)}
          >
            <option>write</option>
            <option>read</option>
          </select>
        </Field>
        {sizes(
          "Size",
          [1, 10, 100, 500, 1024, 5120, 10240, 51200].map((n) => n * 1048576),
        )}
        {sizes(
          "Block",
          [4, 16, 64, 128, 512, 1024, 4096].map((n) => n * 1024),
        )}
        {numeric("Threads", "Workers", 1, 128)}
        {numeric(
          "Seconds",
          "Duration per iteration (seconds, 0 = one pass)",
          0,
          86400,
        )}
        {c.Mode === "mixed" &&
          numeric("ReadPercent", "Read percentage", 0, 100)}
      </div>
      <button type="button" className="advanced" onClick={() => A(!advanced)}>
        <SlidersHorizontal size={15} /> Advanced configuration{" "}
        <span>{advanced ? "−" : "+"}</span>
      </button>
      {advanced && (
        <>
          <div className="fields">
            {numeric("Iterations", "Iterations", 1, 10000)}
            {numeric("Queue", "Queue depth per worker", 1, 1)}
          </div>
          <div className="checks">
            {(
              [
                ["Direct", "Bypass OS cache"],
                ["Durable", "Sync each write"],
                ["Verify", "Verify SHA-256 checksums"],
                ["Compressible", "Use compressible data"],
              ] as const
            ).map(([k, n]) => (
              <label key={k}>
                <input
                  type="checkbox"
                  checked={c[k]}
                  onChange={(e) => put(k, e.target.checked)}
                />
                {n}
              </label>
            ))}
          </div>
        </>
      )}
      <div className="formfoot">
        <span>Temporary files · automatic cleanup</span>
        <button className="primary" disabled={busy}>
          <Play size={15} /> Start benchmark
        </button>
      </div>
    </form>
  );
}
