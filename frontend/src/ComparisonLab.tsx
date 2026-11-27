import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, HardDrive, History, Server } from "lucide-react";
import { api, bytes, number, type Device, type Session } from "./model";
import { Plot } from "./Plot";

function targetLabel(target: string, devices: Device[]) {
  let path = target;
  if (target.includes("://")) {
    try {
      const url = new URL(target);
      if (url.protocol !== "file:") return url.host || target;
      path = decodeURIComponent(url.pathname);
    } catch {
      return target;
    }
  }
  const mount = devices
    .filter(
      (d) =>
        d.Mount !== "/" &&
        d.Mount &&
        (path === d.Mount || path.startsWith(d.Mount + "/")),
    )
    .sort((a, b) => b.Mount.length - a.Mount.length)[0]?.Mount;
  if (mount) return mount.split("/").filter(Boolean).at(-1) || mount;
  const volume = path.match(
    /^\/(?:Volumes|mnt|media\/[^/]+|run\/media\/[^/]+)\/([^/]+)/,
  );
  return (
    volume?.[1] ||
    path.split("/").filter(Boolean).at(-1) ||
    path ||
    "Unknown target"
  );
}

type Props = {
  history: Session[];
  latest: Session | null;
  devices: Device[];
  ids: number[] | null;
  select: (ids: number[]) => void;
  colors: string[];
};

export function ComparisonLab({
  history,
  latest,
  devices,
  ids,
  select,
  colors,
}: Props) {
  const [open, setOpen] = useState(
    () => localStorage.getItem("comparison-history") !== "hidden",
  );
  const requests = useRef(new Map<number, Promise<Session>>());
  const [details, setDetails] = useState<Map<number, Session>>(new Map());
  const [error, setError] = useState("");
  const chosen = useMemo(
    () => new Set(ids ?? (latest ? [latest.ID] : [])),
    [ids, latest],
  );
  const selected = useMemo(
    () => history.filter((r) => chosen.has(r.ID)),
    [history, chosen],
  );

  useEffect(() => {
    let current = true;
    setError("");
    const needed = new Set(
      selected.filter((r) => r.ID !== latest?.ID).map((r) => r.ID),
    );
    const cache = requests.current;
    for (const id of cache.keys()) {
      if (!needed.has(id)) cache.delete(id);
    }
    for (const id of needed) {
      if (!cache.has(id)) cache.set(id, api().Session(id));
    }
    Promise.allSettled(cache.values()).then((results) => {
      if (!current) return;
      const next = new Map<number, Session>();
      const errors: string[] = [];
      for (const result of results) {
        if (result.status === "fulfilled")
          next.set(result.value.ID, result.value);
        else errors.push(String(result.reason));
      }
      setDetails(next);
      setError(errors.join(" · "));
    });
    return () => {
      current = false;
    };
  }, [selected, latest]);

  return (
    <section className="comparison">
      <div className="panel">
        <button
          className="comparison-toggle"
          aria-expanded={open}
          aria-controls="comparison-history"
          onClick={() => {
            localStorage.setItem(
              "comparison-history",
              open ? "hidden" : "open",
            );
            setOpen(!open);
          }}
        >
          <History size={17} /> Session history
          <span>
            {selected.length} selected / {history.length}
          </span>
          <ChevronDown size={17} />
        </button>
        <div
          id="comparison-history"
          className="scroll comparison-history"
          hidden={!open}
        >
          {history.length ? (
            <table>
              <thead>
                <tr>
                  <th aria-label="Compare" />
                  <th>Drive / target</th>
                  <th aria-sort="descending">Started ↓</th>
                  <th>
                    Read <span className="rate-unit">MiB/s</span>
                  </th>
                  <th>
                    Write <span className="rate-unit">MiB/s</span>
                  </th>
                  <th>Workload</th>
                </tr>
              </thead>
              <tbody>
                {history.map((r) => {
                  const name = targetLabel(r.Config.Target, devices);
                  const checked = chosen.has(r.ID);
                  const remote = /^(sftp|ssh|smb|iperf3):/.test(
                    r.Config.Target,
                  );
                  const Icon = remote ? Server : HardDrive;
                  return (
                    <tr key={r.ID} className={checked ? "compared" : ""}>
                      <td>
                        <input
                          type="checkbox"
                          id={"compare-" + r.ID}
                          checked={checked}
                          aria-label={`Compare ${name}, session #${r.ID}`}
                          onChange={(e) =>
                            select(
                              e.target.checked
                                ? [...chosen, r.ID]
                                : [...chosen].filter((id) => id !== r.ID),
                            )
                          }
                        />
                      </td>
                      <td>
                        <label htmlFor={"compare-" + r.ID}>
                          <span className="comparison-target">
                            <Icon size={16} />
                            {name}
                          </span>
                          <small>{r.Config.Target}</small>
                        </label>
                      </td>
                      <td>
                        <time dateTime={r.Started}>
                          {new Date(r.Started).toLocaleString()}
                        </time>
                        <small>
                          #{r.ID} · {r.Status}
                        </small>
                      </td>
                      <td className="comparison-rate">
                        {r.Summary.Read > 0 ? number(r.Summary.Read) : "—"}
                      </td>
                      <td className="comparison-rate">
                        {r.Summary.Write > 0 ? number(r.Summary.Write) : "—"}
                      </td>
                      <td>
                        {r.Config.Mode} · {bytes(r.Config.Size)}
                        <small>{r.Scope}</small>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          ) : (
            <p className="empty">Run a benchmark to start a comparison.</p>
          )}
        </div>
      </div>
      {error && (
        <p role="alert" className="alert">
          {error}
        </p>
      )}
      {(["Read", "Write", "Latency", "IOPS"] as const).map((k) => (
        <div key={k} className="panel">
          <div className="sectiontitle">
            <h2>{k}</h2>
          </div>
          <Plot
            group="compare"
            unit={k === "Latency" ? "ms" : k === "IOPS" ? "IOPS" : "MiB/s"}
            lines={selected.map((r, i) => ({
              name: targetLabel(r.Config.Target, devices) + " · #" + r.ID,
              color: colors[i % colors.length],
              key: k,
              samples:
                r.Scope === "network only" && (k === "Latency" || k === "IOPS")
                  ? []
                  : (r.ID === latest?.ID ? latest : details.get(r.ID))
                      ?.Samples || [],
            }))}
          />
        </div>
      ))}
    </section>
  );
}
