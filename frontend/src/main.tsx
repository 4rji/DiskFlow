import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  BarChart3,
  Check,
  ChevronRight,
  CircleDot,
  Clock3,
  Database,
  Download,
  FolderOpen,
  HardDrive,
  History,
  Layers3,
  LayoutDashboard,
  Monitor,
  Network,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Server,
  SlidersHorizontal,
  Square,
  Terminal,
  Trash2,
  X,
  Zap,
} from "lucide-react";
import {
  api,
  bytes,
  defaults,
  number,
  type Device,
  type Profile,
  type Session,
  type Sample,
} from "./model";
import { Field, Studio } from "./Studio";
import { Plot, type Line } from "./Plot";
import "./style.css";
const nav = [
  ["Mission Control", LayoutDashboard],
  ["Benchmark Studio", SlidersHorizontal],
  ["Live Performance", Activity],
  ["Comparison Lab", BarChart3],
  ["Connection Manager", Network],
  ["History & Reports", History],
] as const;
type Page = (typeof nav)[number][0];
const descriptions: Record<Page, string> = {
  "Mission Control": "Storage, connections and benchmark activity at a glance.",
  "Benchmark Studio": "Configure a workload and measure your storage target.",
  "Live Performance": "Follow throughput, latency and host utilization.",
  "Comparison Lab": "Compare recorded sessions on a shared time axis.",
  "Connection Manager":
    "Manage local paths, mounted shares and remote endpoints.",
  "History & Reports": "Inspect measured sessions and export their results.",
};
const colors = [
  "#c0f784",
  "#76c4fa",
  "#bd9cf9",
  "#ffb579",
  "#f395ac",
  "#70dad0",
];
const blank: Profile = {
  Name: "",
  Target: "",
  KeyFile: "",
  KnownHosts: "",
  HasSecret: false,
};
function Topology({ active }: { active: boolean }) {
  return (
    <div
      className={"topology " + (active ? "flowing" : "")}
      aria-label="Host to storage data path"
    >
      <div className="hostnode">
        <Monitor size={27} />
      </div>
      <div className="traces">
        <i />
        <i />
        <i />
      </div>
      <div className="drives">
        <i />
        <i />
        <i />
      </div>
    </div>
  );
}
function App() {
  const [page, setPage] = useState<Page>("Mission Control"),
    [devices, setDevices] = useState<Device[]>([]),
    [profiles, setProfiles] = useState<Profile[]>([]),
    [hosts, setHosts] = useState<Profile[]>([]),
    [history, setHistory] = useState<Session[]>([]),
    [last, setLast] = useState<Session | null>(null),
    [cfg, setConfig] = useState(defaults),
    [busy, setBusy] = useState(false),
    [paused, setPaused] = useState(false),
    [samples, setSamples] = useState<Sample[]>([]),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [detail, setDetail] = useState<Device | null>(null),
    [selected, setSelected] = useState<Session[]>([]),
    [profile, setProfile] = useState<Profile>(blank),
    [secret, setSecret] = useState(""),
    [showForm, setShowForm] = useState(false),
    [format, setFormat] = useState("json"),
    [loading, setLoading] = useState(false),
    [online, setOnline] = useState(false),
    [inspection, setInspection] = useState<Session | null>(null);
  const fail = (e: unknown) => setError(String(e));
  const act = async (fn: () => Promise<void>) => {
    setError("");
    try {
      await fn();
    } catch (e) {
      fail(e);
    }
  };
  async function historyLoad() {
    const list = await api().History();
    setHistory(list);
    const latest = list.find((r) => r.Status === "completed");
    setLast(latest ? await api().Session(latest.ID) : null);
  }
  async function refresh() {
    setLoading(true);
    try {
      const a = api();
      const [ds, ps] = await Promise.all([
        a.Devices(),
        a.Profiles(),
        historyLoad(),
      ]);
      setDevices(ds);
      setProfiles(ps);
      setHosts((await a.DetectedHosts()) || []);
      setOnline(true);
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => {
    act(async () => {
      await refresh();
      const home = await api().Home();
      setConfig((c) => ({ ...c, Target: c.Target || home }));
    });
    const off = window.runtime?.EventsOn("sample", (s: Sample) =>
      setSamples((prev) => [...prev.slice(-599), s]),
    );
    const end = window.runtime?.EventsOn(
      "finished",
      (r: Session, err: string) => {
        setBusy(false);
        setPaused(false);
        if (err) setError(err);
        else setNotice("Session " + r.ID + " completed");
        if (r.ID) setInspection(r);
        act(historyLoad).then(() => {
          if (err) setError(err);
        });
      },
    );
    return () => {
      off?.();
      end?.();
    };
  }, []);
  useEffect(() => {
    if (!notice) return;
    const t = setTimeout(() => setNotice(""), 5000);
    return () => clearTimeout(t);
  }, [notice]);
  const go = (p: Page) => {
    setPage(p);
    setDetail(null);
    setError("");
  };
  const start = () =>
    act(async () => {
      setSamples([]);
      setInspection(null);
      setBusy(true);
      setPaused(false);
      go("Live Performance");
      try {
        await api().Start(cfg);
      } catch (e) {
        setBusy(false);
        throw e;
      }
    });
  const shown = busy ? samples : inspection?.Samples || last?.Samples || [];
  const latest = shown.at(-1);
  const traffic = (data: Sample[]): Line[] => [
    { name: "Read", key: "Read", color: colors[1], samples: data },
    { name: "Write", key: "Write", color: colors[0], samples: data },
  ];
  const targetURL = cfg.Target.startsWith("@")
    ? profiles.find((p) => "@" + p.Name === cfg.Target)?.Target || ""
    : cfg.Target;
  const pauseOK = !/^(ssh|iperf3):/.test(targetURL);
  const networkOnly = busy
    ? targetURL.startsWith("iperf3:")
    : (inspection || last)?.Scope === "network only";
  function inventory() {
    return (
      <div className="panel">
        <div className="sectiontitle">
          <h2>
            <HardDrive />
            Storage targets
          </h2>
          <span className="count">{devices.length}</span>
        </div>
        {devices.length === 0 ? (
          <p className="empty">No mounted volumes discovered.</p>
        ) : (
          devices.map((d) => (
            <button
              className="device"
              key={d.Mount}
              onClick={() => setDetail(d)}
            >
              <span className="squareicon">
                <HardDrive />
              </span>
              <span className="devname">
                <strong>{d.Name}</strong>
                <small>{d.Mount}</small>
              </span>
              <span className="fsp">{d.FS}</span>
              <div className="capacity">
                <span>
                  {d.Total ? bytes(d.Free) + " free" : "Capacity unavailable"}
                </span>
                <div>
                  <i
                    style={{
                      width: (d.Total ? (d.Used / d.Total) * 100 : 0) + "%",
                    }}
                  />
                </div>
              </div>
              <ChevronRight size={15} />
            </button>
          ))
        )}
      </div>
    );
  }
  function sessions() {
    return (
      <div className="panel">
        <div className="sectiontitle">
          <h2>
            <Clock3 />
            Recorded sessions
          </h2>
          <span className="count">{history.length}</span>
        </div>
        {!history.length ? (
          <p className="empty">
            Completed and interrupted benchmarks will appear here.
          </p>
        ) : (
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Session / target</th>
                  <th>Workload</th>
                  <th>Read</th>
                  <th>Write</th>
                  <th>Status</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {(page === "Mission Control"
                  ? history.slice(0, 4)
                  : history
                ).map((r) => (
                  <tr key={r.ID}>
                    <td>
                      <strong>
                        #{r.ID} · {r.Config.Target}
                      </strong>
                      <small>{new Date(r.Started).toLocaleString()}</small>
                    </td>
                    <td>{r.Config.Mode}</td>
                    <td>{number(r.Summary.Read)} MiB/s</td>
                    <td>{number(r.Summary.Write)} MiB/s</td>
                    <td>{r.Status}</td>
                    <td>
                      <button
                        title="Inspect session"
                        onClick={() =>
                          act(async () => {
                            setInspection(await api().Session(r.ID));
                            go("History & Reports");
                          })
                        }
                      >
                        <ArrowUpRight size={15} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    );
  }
  function summary(r: Session) {
    return (
      <div className="panel form">
        <div className="sectiontitle plain">
          <h2>Session #{r.ID}</h2>
          <div className="actions">
            <select value={format} onChange={(e) => setFormat(e.target.value)}>
              {["json", "csv", "html"].map((f) => (
                <option key={f}>{f}</option>
              ))}
            </select>
            <button
              onClick={() =>
                act(async () => {
                  const path = await api().Export(r.ID, format);
                  if (path) setNotice("Saved " + path);
                })
              }
            >
              <Download size={15} />
              Export
            </button>
          </div>
        </div>
        <div className="facts">
          {Object.entries({
            Target: r.Config.Target,
            Measurement: r.Scope,
            Status: r.Status,
            Workload: r.Config.Mode + " / " + r.Config.Pattern,
            "Working set": bytes(r.Config.Size),
            "Block size": bytes(r.Config.Block),
            "I/O":
              (r.Config.Direct ? "Cache bypass" : "Buffered") +
              (r.Config.Durable ? " + sync" : ""),
            Workers: r.Config.Threads,
            Duration: number(r.Summary.Seconds, 3) + " s",
            Verification: r.Verified ? "SHA-256 passed" : "Unverified",
            ...(r.Scope === "network only"
              ? {}
              : Object.fromEntries(
                  (["Min", "Mean", "Max", "P50", "P95", "P99"] as const).map(
                    (k) => [k + " latency", number(r.Summary[k], 4) + " ms"],
                  ),
                )),
          }).map(([k, v]) => (
            <div key={k}>
              <small>{k}</small>
              <strong>{v}</strong>
            </div>
          ))}
        </div>
        {r.Error && <p className="alert">{r.Error}</p>}
        <Plot lines={traffic(r.Samples || [])} unit="MiB/s" />
      </div>
    );
  }
  return (
    <div className="shell">
      <aside>
        <div className="brand">
          <span className="brandmark">
            <Layers3 />
          </span>
          Disk <em>Flow</em>
        </div>
        <div className="navlabel">WORKSPACE</div>
        <nav>
          {nav.map(([n, Icon], i) => (
            <div key={n}>
              {i === 3 && (
                <div className="navlabel second">ANALYSIS & DATA</div>
              )}
              <button
                className={page === n ? "current" : ""}
                onClick={() => go(n)}
              >
                <Icon size={17} />
                {n}
                {page === n && <i />}
              </button>
            </div>
          ))}
        </nav>
        <div className="sidefoot">
          <span className="engineicon">
            <Terminal size={17} />
          </span>
          <div>
            <strong>Benchmark engine</strong>
            <small>
              <i className={online ? "dot" : "dimdot"} />
              {online ? "Connected" : "Connecting"}
            </small>
          </div>
        </div>
      </aside>
      <main>
        <header>
          <div>
            <Layers3 size={14} />
            Workspace <ChevronRight size={13} />
            <b>{page}</b>
          </div>
          <span>
            <i className={busy ? "pulse" : "dot"} />
            {busy
              ? "Benchmark active"
              : online
                ? "Engine online"
                : "Engine offline"}
          </span>
        </header>
        <article>
          <div className="pagetitle">
            <div>
              <h1>{page}</h1>
              <p>{descriptions[page]}</p>
            </div>
            {page === "Mission Control" ? (
              <button
                className="primary"
                onClick={() => go("Benchmark Studio")}
              >
                <Plus size={16} /> New benchmark
              </button>
            ) : page === "Connection Manager" ? (
              <button
                className="primary"
                onClick={() => setShowForm(!showForm)}
              >
                <Plus size={16} /> Add profile
              </button>
            ) : null}
          </div>
          {error && (
            <div role="alert" className="alert">
              {error}
              <button aria-label="Dismiss error" onClick={() => setError("")}>
                <X size={15} />
              </button>
            </div>
          )}
          {notice && (
            <div role="status" className="notice">
              <Check size={15} />
              {notice}
            </div>
          )}
          {page === "Mission Control" && (
            <>
              <section className="hero">
                <div>
                  <span className="eyebrow">
                    <i className="dot" /> BENCHMARK ENGINE
                  </span>
                  <h2>
                    {busy ? "Benchmark in progress" : "Ready to benchmark"}
                  </h2>
                  <p>
                    {busy
                      ? cfg.Target
                      : "Measure everything. Bottleneck nothing."}
                  </p>
                  <button
                    onClick={() =>
                      go(busy ? "Live Performance" : "Benchmark Studio")
                    }
                  >
                    {busy ? "View live performance" : "Open Benchmark Studio"}
                    <ArrowRight size={15} />
                  </button>
                </div>
                <Topology active={busy} />
              </section>
              <div className="stats">
                {[
                  [
                    HardDrive,
                    "Storage targets",
                    devices.length,
                    "Mounted volumes",
                  ],
                  [Network, "Connections", profiles.length, "Saved profiles"],
                  [
                    Activity,
                    "Active benchmarks",
                    busy ? 1 : 0,
                    busy ? "In progress" : "Engine idle",
                  ],
                  [
                    History,
                    "Recorded sessions",
                    history.length,
                    "Local history",
                  ],
                ].map(([Icon, n, v, sub], i) => {
                  const Ic = Icon as typeof HardDrive;
                  return (
                    <button
                      key={String(n)}
                      className={"stat s" + i}
                      onClick={() =>
                        i === 0
                          ? document
                              .getElementById("inventory")
                              ?.scrollIntoView({ behavior: "smooth" })
                          : go(
                              i === 1
                                ? "Connection Manager"
                                : i === 2
                                  ? "Live Performance"
                                  : "History & Reports",
                            )
                      }
                    >
                      <span>
                        <Ic size={17} />
                        {String(n)}
                      </span>
                      <strong>{String(v)}</strong>
                      <small>{String(sub)}</small>
                    </button>
                  );
                })}
              </div>
              <div className="dashgrid">
                <div id="inventory">{inventory()}</div>
                <div className="panel">
                  <div className="sectiontitle">
                    <h2>
                      <Activity />
                      Throughput
                    </h2>
                    <small>
                      {busy ? "Live" : last ? "Session #" + last.ID : "MiB/s"}
                    </small>
                  </div>
                  <Plot
                    lines={traffic(busy ? samples : last?.Samples || [])}
                    unit="MiB/s"
                  />
                </div>
              </div>
              {sessions()}
              <button
                className="quiet"
                onClick={() => act(refresh)}
                disabled={loading}
              >
                <RefreshCw size={14} />
                {loading ? "Refreshing" : "Refresh workspace"}
              </button>
            </>
          )}
          {page === "Benchmark Studio" && (
            <Studio
              c={cfg}
              set={setConfig}
              devices={devices}
              profiles={profiles}
              start={start}
              busy={busy}
              error={fail}
            />
          )}
          {page === "Live Performance" && (
            <>
              <div className="panel runbar">
                <div>
                  <span className="eyebrow">
                    <i className="dot" />
                    {busy ? (paused ? "PAUSED" : "RUNNING") : "SESSION MONITOR"}
                  </span>
                  <h2>
                    {busy
                      ? cfg.Target
                      : (inspection || last)?.Config.Target ||
                        "Awaiting a benchmark"}
                  </h2>
                </div>
                <div className="actions">
                  {busy ? (
                    <>
                      {pauseOK && (
                        <button
                          onClick={() =>
                            act(async () => {
                              await api().Pause(!paused);
                              setPaused(!paused);
                            })
                          }
                        >
                          {paused ? <Play size={15} /> : <Pause size={15} />}{" "}
                          {paused ? "Resume" : "Pause"}
                        </button>
                      )}
                      <button onClick={() => act(async () => api().Cancel())}>
                        <Square size={14} /> Cancel
                      </button>
                    </>
                  ) : (
                    <button onClick={() => go("Benchmark Studio")}>
                      Open studio <ArrowRight size={15} />
                    </button>
                  )}
                </div>
              </div>
              <div className="progress">
                <i style={{ width: (latest?.Progress || 0) * 100 + "%" }} />
              </div>
              <div className="stats">
                {[
                  [ArrowDownLeft, "Read", latest?.Read, "MiB/s"],
                  [ArrowUpRight, "Write", latest?.Write, "MiB/s"],
                  [
                    Zap,
                    "Operations",
                    networkOnly ? undefined : latest?.IOPS,
                    "IOPS",
                  ],
                  [
                    CircleDot,
                    "Progress",
                    latest ? latest.Progress * 100 : undefined,
                    "%",
                  ],
                ].map(([Icon, n, v, u]) => {
                  const Ic = Icon as typeof Zap;
                  return (
                    <div className="stat" key={String(n)}>
                      <span>
                        <Ic size={16} />
                        {String(n)}
                      </span>
                      <strong>{number(v as number | undefined)}</strong>
                      <small>{String(u)}</small>
                    </div>
                  );
                })}
              </div>
              <div className="plots">
                {[
                  ["Throughput", "MiB/s", ["Read", "Write"]],
                  ["I/O operations", "IOPS", ["IOPS"]],
                  ["Operation latency", "ms", ["Latency"]],
                  ["Host utilization", "%", ["CPU", "Memory"]],
                  ["Network utilization", "MiB/s", ["Network"]],
                  ["Disk temperature", "°C", ["Temperature"]],
                ]
                  .filter(([title]) => !networkOnly || title === "Throughput")
                  .map(([title, unit, keys]) => (
                    <div className="panel" key={String(title)}>
                      <div className="sectiontitle">
                        <h2>{title}</h2>
                      </div>
                      <Plot
                        group="live"
                        unit={String(unit)}
                        lines={(keys as string[]).map((k, i) => ({
                          name: k,
                          color: colors[i],
                          key: k as keyof Sample,
                          samples: shown,
                        }))}
                      />
                    </div>
                  ))}
              </div>
            </>
          )}
          {page === "History & Reports" && (
            <>
              {sessions()}
              {inspection && summary(inspection)}
            </>
          )}
          {page === "Comparison Lab" && (
            <>
              <div className="panel form">
                <h2>Select sessions</h2>
                {!history.length && (
                  <p className="empty">
                    Run a benchmark to start a comparison.
                  </p>
                )}
                <div className="checks">
                  {history.map((r) => (
                    <label key={r.ID}>
                      <input
                        type="checkbox"
                        checked={selected.some((s) => s.ID === r.ID)}
                        onChange={(e) => {
                          if (!e.target.checked)
                            setSelected((v) => v.filter((s) => s.ID !== r.ID));
                          else
                            act(async () => {
                              const full = await api().Session(r.ID);
                              setSelected((v) => [
                                ...v.filter((s) => s.ID !== r.ID),
                                full,
                              ]);
                            });
                        }}
                      />
                      #{r.ID} · {r.Config.Target} · {r.Config.Mode} ·{" "}
                      {bytes(r.Config.Size)} · {r.Scope}
                    </label>
                  ))}
                </div>
              </div>
              {(["Read", "Write", "Latency", "IOPS"] as const).map((k) => (
                <div key={k} className="panel">
                  <div className="sectiontitle">
                    <h2>{k}</h2>
                  </div>
                  <Plot
                    group="compare"
                    unit={
                      k === "Latency" ? "ms" : k === "IOPS" ? "IOPS" : "MiB/s"
                    }
                    lines={selected.map((r, i) => ({
                      name: "#" + r.ID,
                      color: colors[i % colors.length],
                      key: k,
                      samples:
                        r.Scope === "network only" &&
                        (k === "Latency" || k === "IOPS")
                          ? []
                          : r.Samples || [],
                    }))}
                  />
                </div>
              ))}
            </>
          )}
          {page === "Connection Manager" && (
            <>
              {hosts.length > 0 && (
                <div className="panel">
                  <div className="sectiontitle">
                    <h2>
                      <Network />
                      Configured SSH hosts
                    </h2>
                  </div>
                  {hosts.map((h, i) => (
                    <div key={i} className="device">
                      <Server size={17} />
                      <span className="devname">
                        <strong>{h.Name}</strong>
                        <small>{h.Target}</small>
                      </span>
                      <button
                        onClick={() => {
                          setProfile(h);
                          setShowForm(true);
                        }}
                      >
                        Create profile
                      </button>
                    </div>
                  ))}
                </div>
              )}
              {showForm && (
                <form
                  className="panel form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    act(async () => {
                      await api().SaveProfile(profile, secret);
                      setSecret("");
                      setProfile(blank);
                      setShowForm(false);
                      setProfiles(await api().Profiles());
                    });
                  }}
                >
                  <h2>New connection</h2>
                  <div className="fields">
                    {(
                      [
                        ["Name", "Profile name", "Lab storage"],
                        [
                          "Target",
                          "Directory or connection URL",
                          "sftp://user@server/data",
                        ],
                        [
                          "KeyFile",
                          "SSH private key path",
                          "~/.ssh/id_ed25519",
                        ],
                        [
                          "KnownHosts",
                          "Known hosts file",
                          "~/.ssh/known_hosts",
                        ],
                      ] as const
                    ).map(([k, n, ph]) => (
                      <Field key={k} title={n}>
                        <input
                          required={k === "Name" || k === "Target"}
                          placeholder={ph}
                          value={profile[k]}
                          onChange={(e) =>
                            setProfile({ ...profile, [k]: e.target.value })
                          }
                        />
                      </Field>
                    ))}
                    <Field title="Password or key passphrase">
                      <input
                        type="password"
                        autoComplete="new-password"
                        value={secret}
                        onChange={(e) => setSecret(e.target.value)}
                      />
                      <small>
                        Stored in the operating system credential store.
                      </small>
                    </Field>
                  </div>
                  <div className="formfoot">
                    <span>SSH host keys must already be trusted.</span>
                    <button className="primary">Save profile</button>
                  </div>
                </form>
              )}
              <div className="panel">
                <div className="sectiontitle">
                  <h2>
                    <Server />
                    Saved profiles
                  </h2>
                  <span className="count">{profiles.length}</span>
                </div>
                {!profiles.length && (
                  <p className="empty">
                    Add a local directory, mounted share or remote endpoint.
                  </p>
                )}
                {profiles.map((p) => (
                  <div className="device" key={p.Name}>
                    <Network size={20} />
                    <span className="devname">
                      <strong>{p.Name}</strong>
                      <small>{p.Target}</small>
                    </span>
                    <button
                      title="Use profile"
                      onClick={() => {
                        setConfig({ ...cfg, Target: "@" + p.Name });
                        go("Benchmark Studio");
                      }}
                    >
                      <Play size={15} />
                    </button>
                    <button
                      title="Remove profile"
                      onClick={() => {
                        if (
                          confirm(
                            "Remove profile " +
                              p.Name +
                              " and its stored credential?",
                          )
                        )
                          act(async () => {
                            await api().RemoveProfile(p.Name);
                            setProfiles(await api().Profiles());
                          });
                      }}
                    >
                      <Trash2 size={15} />
                    </button>
                  </div>
                ))}
              </div>
            </>
          )}
        </article>
      </main>
      {detail && (
        <div className="scrim" onClick={() => setDetail(null)}>
          <div
            role="dialog"
            aria-label="Storage details"
            className="panel modal"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="sectiontitle">
              <h2>
                <Database />
                {detail.Name}
              </h2>
              <button aria-label="Close" onClick={() => setDetail(null)}>
                <X size={17} />
              </button>
            </div>
            <div className="facts">
              {Object.entries({
                "Mount point": detail.Mount,
                Model: detail.Model,
                Device: detail.Source,
                Filesystem: detail.FS,
                Interface: detail.Interface,
                Encryption: detail.Encryption,
                "SMART health": detail.Health,
                "Negotiated speed": detail.Speed,
                Capacity: detail.Total ? bytes(detail.Total) : "",
                Used: detail.Total ? bytes(detail.Used) : "",
                Available: detail.Total ? bytes(detail.Free) : "",
                Access: detail.ReadOnly ? "Read only" : "Read/write mount",
              }).map(([k, v]) => (
                <div key={k}>
                  <small>{k}</small>
                  <strong>{v || "Unavailable"}</strong>
                </div>
              ))}
            </div>
            <button
              className="primary"
              disabled={detail.ReadOnly}
              onClick={() => {
                setConfig({ ...cfg, Target: detail.Mount });
                go("Benchmark Studio");
              }}
            >
              <FolderOpen size={15} />
              Use this target
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
