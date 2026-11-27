import { useState } from "react";
import { FolderOpen, Play, SlidersHorizontal } from "lucide-react";
import { api, defaults, type Config, type Device, type Profile } from "./model";
import { PresetField } from "./PresetField";

export function Field({
  title,
  children,
  help,
}: {
  title: string;
  help?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="field">
      <span>{title}</span>
      {children}
      {help && <small className="field-help">{help}</small>}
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
  start: (config: Config) => void;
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
  const [advanced, setAdvanced] = useState(false);
  const [custom, setCustom] = useState(false);
  const [sessionType, preset] = presetFor(c.Target);
  function presetFor(
    target: string,
  ): ["disk" | "transfer" | "network", Config] {
    const url = target.startsWith("@")
      ? (profiles.find((p) => "@" + p.Name === target)?.Target ?? "")
      : target;
    if (url.startsWith("iperf3://"))
      return [
        "network",
        {
          ...defaults,
          Target: target,
          Pattern: "write",
          Direct: false,
          Seconds: 10,
        },
      ];
    if (/^(sftp|smb):/.test(url))
      return ["transfer", { ...defaults, Target: target, Direct: false }];
    return ["disk", { ...defaults, Target: target }];
  }
  function selectTarget(target: string) {
    const [nextType, nextPreset] = presetFor(target);
    set(nextType === sessionType ? { ...c, Target: target } : nextPreset);
  }
  const workloadHelp: Record<string, string> = {
    sequential:
      "Recorre el archivo en orden. Sirve para medir la velocidad al copiar archivos grandes.",
    random:
      "Salta entre posiciones del archivo. Los bloques pequeños muestran cuánto tarda cada acceso.",
    mixed:
      "Alterna lecturas y escrituras en posiciones aleatorias según el porcentaje que elijas.",
    sustained:
      "Repite la transferencia durante el tiempo elegido para ver si la velocidad se mantiene.",
    concurrent:
      "Cada trabajador usa su propio archivo. Sirve para probar varias copias a la vez.",
    "small-files":
      "Usa muchos archivos pequeños. Cada operación incluye abrir, transferir y cerrar un archivo.",
  };

  const put = <K extends keyof Config>(k: K, v: Config[K]) =>
    set({ ...c, [k]: v });
  const numeric = (
    k: "Iterations" | "Queue" | "ReadPercent",
    name: string,
    min: number,
    max: number,
    help: string,
  ) => (
    <Field title={name} help={help}>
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
        start(custom ? c : preset);
      }}
    >
      <h2>
        {custom
          ? "Custom benchmark"
          : sessionType === "disk"
            ? "Disk speed test"
            : sessionType === "transfer"
              ? "File transfer test"
              : "Network speed test"}
      </h2>
      <div className="fields">
        <Field
          title="Connection method"
          help="Elige cómo llegar al destino. Para un disco interno o USB, usa la primera opción."
        >
          <select
            value={method}
            onChange={(e) => {
              const v = e.target.value;
              M(v);
              selectTarget(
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
        <Field
          title="Target"
          help={
            sessionType === "network"
              ? "Servidor iperf3 que recibirá la prueba."
              : "Carpeta del disco que quieres medir. Disk Flow crea y elimina sus propios archivos temporales."
          }
        >
          {method === "profile" ? (
            <select
              required
              value={c.Target}
              onChange={(e) => selectTarget(e.target.value)}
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
                onChange={(e) => selectTarget(e.target.value)}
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
                      if (path) selectTarget(path);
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
      </div>
      {!custom && (
        <p className="default-description">
          {sessionType === "disk"
            ? "Escribe un archivo temporal de 1 GB en bloques de 4 MB, sincroniza los datos y vuelve a leerlo. Omite la caché del sistema y muestra una velocidad para cada pasada."
            : sessionType === "transfer"
              ? "Escribe y vuelve a leer 1 GB a través de la red. Mide la velocidad de transferencia con búfer. El servidor debe admitir la sincronización al terminar la escritura."
              : "Envía datos durante 10 segundos al servidor iperf3 para medir la velocidad de la red."}
        </p>
      )}
      {custom && (
        <>
          <div className="fields custom-fields">
            {sessionType !== "network" && (
              <Field title="Workload" help={workloadHelp[c.Mode]}>
                <select
                  value={c.Mode}
                  onChange={(e) => {
                    const Mode = e.target.value;
                    set({
                      ...c,
                      Mode,
                      Pattern:
                        Mode !== "sequential" && c.Pattern === "write-read"
                          ? "write"
                          : c.Pattern,
                      Threads:
                        Mode === "concurrent"
                          ? Math.max(c.Threads, 4)
                          : c.Threads,
                      Seconds:
                        Mode === "sustained" ? c.Seconds || 60 : c.Seconds,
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
            )}
            <fieldset className="preset-field">
              <legend>Direction</legend>
              {c.Mode === "mixed" ? (
                <span>Read and write</span>
              ) : (
                <div className="preset-options">
                  {(c.Mode === "sequential" && sessionType !== "network"
                    ? ["write-read", "read", "write"]
                    : ["read", "write"]
                  ).map((pattern) => (
                    <button
                      type="button"
                      key={pattern}
                      aria-pressed={c.Pattern === pattern}
                      onClick={() =>
                        set({
                          ...c,
                          Pattern: pattern,
                          Seconds: pattern === "write-read" ? 0 : c.Seconds,
                        })
                      }
                    >
                      {pattern === "write-read"
                        ? "Write then read"
                        : pattern === "read"
                          ? "Read"
                          : "Write"}
                    </button>
                  ))}
                </div>
              )}
              <small className="field-help">
                {sessionType === "network"
                  ? "Write envía tráfico al servidor. Read lo recibe."
                  : "Write mide escritura. Read mide lectura. Con Write then read obtienes ambas velocidades por separado."}
              </small>
            </fieldset>
            {(["Size", "Block", "Threads", "Seconds"] as const)
              .filter(
                (setting) =>
                  !(
                    sessionType === "network" &&
                    (setting === "Size" || setting === "Block")
                  ) && !(c.Pattern === "write-read" && setting === "Seconds"),
              )
              .map((setting) => (
                <PresetField
                  key={c.Mode + setting}
                  setting={setting}
                  help={
                    {
                      Size: "Datos totales por pasada. 100 MB transfiere 100 veces más que 1 MB. Una prueba más larga permite observar mejor la velocidad sostenida.",
                      Block:
                        "Datos por operación. Para recorrer 100 MB en bloques de 1 MB hacen falta 100 operaciones. Un bloque pequeño mide mejor los accesos cortos.",
                      Threads:
                        "Transferencias simultáneas. Usa 1 para medir una copia y más para probar varias a la vez.",
                      Seconds:
                        sessionType === "network"
                          ? "Tiempo que dura el envío. Con 0 segundos, iperf3 usa 10 segundos."
                          : "One pass recorre una vez el conjunto de datos. Con un tiempo fijo, se repite hasta que termine ese plazo.",
                    }[setting]
                  }
                  value={c[setting]}
                  onChange={(n) => put(setting, n)}
                />
              ))}
            {c.Mode === "mixed" &&
              numeric(
                "ReadPercent",
                "Read percentage",
                0,
                100,
                "Porcentaje de operaciones de lectura. Con 70%, el 30% restante son escrituras.",
              )}
          </div>
          {sessionType !== "network" && (
            <button
              type="button"
              className="advanced"
              aria-expanded={advanced}
              onClick={() => setAdvanced(!advanced)}
            >
              <SlidersHorizontal size={15} /> Advanced configuration{" "}
              <span>{advanced ? "−" : "+"}</span>
            </button>
          )}
          {advanced && sessionType !== "network" && (
            <>
              <div className="fields">
                {numeric(
                  "Iterations",
                  "Iterations",
                  1,
                  10000,
                  "Número de veces que repites cada pasada sobre los mismos archivos.",
                )}
                {numeric(
                  "Queue",
                  "Queue depth per worker",
                  1,
                  1,
                  "Operaciones pendientes por trabajador. Este motor admite una a la vez.",
                )}
              </div>
              <div className="checks">
                {(
                  [
                    [
                      "Direct",
                      "Bypass OS cache",
                      "Pide acceso sin caché del sistema para acercar la medida al disco. Requiere soporte del destino.",
                    ],
                    [
                      "Durable",
                      "Sync each write",
                      "Espera la confirmación de cada bloque escrito. Mide el coste de guardar los cambios con frecuencia.",
                    ],
                    [
                      "Verify",
                      "Verify SHA-256 checksums",
                      "Al terminar, relee los datos y comprueba su integridad fuera del tiempo medido.",
                    ],
                    [
                      "Compressible",
                      "Use compressible data",
                      "Escribe ceros para probar la compresión del disco. Desactivado usa datos difíciles de comprimir.",
                    ],
                  ] as const
                ).map(([k, n, help]) => (
                  <label key={k}>
                    <input
                      type="checkbox"
                      checked={c[k]}
                      onChange={(e) => put(k, e.target.checked)}
                    />
                    <span>
                      {n}
                      <small className="field-help">{help}</small>
                    </span>
                  </label>
                ))}
              </div>
            </>
          )}
        </>
      )}
      <div className="formfoot">
        <button
          type="button"
          onClick={() => {
            if (!custom) set(preset);
            setCustom(!custom);
            setAdvanced(false);
          }}
        >
          {custom ? "Use default settings" : "Customize settings"}
        </button>
        <button className="primary" disabled={busy}>
          <Play size={15} />{" "}
          {custom
            ? "Start benchmark"
            : sessionType === "disk"
              ? "Run default test"
              : sessionType === "network"
                ? "Run network test"
                : "Run transfer test"}
        </button>
      </div>
    </form>
  );
}
