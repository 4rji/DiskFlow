import { useEffect, useRef, useState } from "react";
import { FolderOpen } from "lucide-react";
import { api, type Profile } from "./model";
import { Field } from "./Studio";

type Props = {
  initial: Profile;
  editing: boolean;
  defaultKey: string;
  cancel: () => void;
  saved: () => Promise<void>;
};

export function ProfileForm({
  initial,
  editing,
  defaultKey,
  cancel,
  saved,
}: Props) {
  const [profile, setProfile] = useState(initial);
  const [secret, setSecret] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const ssh = !profile.Target || /^(ssh|sftp):/i.test(profile.Target);
  useEffect(() => {
    form.current?.scrollIntoView({ block: "nearest" });
  }, []);

  function set(
    key: "Name" | "Target" | "KeyFile" | "KnownHosts",
    value: string,
  ) {
    setProfile((p) => ({ ...p, [key]: value }));
  }
  function fileField(
    key: "KeyFile" | "KnownHosts",
    label: string,
    fallback: string,
    help: string,
  ) {
    const privateKey = key === "KeyFile";
    return (
      <div className="field">
        <label htmlFor={key}>{label}</label>
        <div className="inputrow">
          <input
            id={key}
            value={profile[key]}
            placeholder={fallback}
            aria-describedby={key + "-help"}
            onChange={(e) => set(key, e.target.value)}
          />
          <button
            type="button"
            aria-label={"Elegir " + label}
            onClick={async () => {
              try {
                const path = await api().BrowseSSHFile(
                  privateKey ? "key" : "known_hosts",
                  profile[key] || fallback,
                );
                if (path) set(key, path);
              } catch (e) {
                setError(String(e));
              }
            }}
          >
            <FolderOpen size={16} /> Elegir
          </button>
        </div>
        <small className="field-help" id={key + "-help"}>
          {help}
        </small>
      </div>
    );
  }

  return (
    <form
      ref={form}
      className="panel form"
      onSubmit={async (event) => {
        event.preventDefault();
        setError("");
        setSaving(true);
        try {
          if (editing) await api().UpdateSSHFiles(profile);
          else
            await api().SaveProfile(
              ssh ? profile : { ...profile, KeyFile: "", KnownHosts: "" },
              secret,
            );
          await saved();
        } catch (e) {
          setError(String(e));
        } finally {
          setSaving(false);
        }
      }}
    >
      <h2>{editing ? "Edit SSH files" : "New connection"}</h2>
      <div className="fields">
        <Field title="Profile name">
          <input
            required
            readOnly={editing}
            placeholder="Lab storage"
            value={profile.Name}
            onChange={(e) => set("Name", e.target.value)}
          />
        </Field>
        <Field title="Directory or connection URL">
          <input
            required
            readOnly={editing}
            placeholder="sftp://user@server/data"
            value={profile.Target}
            onChange={(e) => set("Target", e.target.value)}
          />
        </Field>
        {ssh &&
          fileField(
            "KeyFile",
            "SSH private key path",
            defaultKey,
            defaultKey
              ? "Al dejarlo vacío se usa " +
                  defaultKey +
                  ". Para cambiarla, elige el archivo privado sin .pub."
              : "Elige tu llave privada o deja el campo vacío para usar el agente SSH o tu contraseña.",
          )}
        {ssh &&
          fileField(
            "KnownHosts",
            "Known hosts file",
            "~/.ssh/known_hosts",
            "Las huellas de este archivo permiten verificar la identidad del servidor.",
          )}
        {!editing && (
          <Field
            title="Password or key passphrase"
            help="Se guarda en el llavero del sistema."
          >
            <input
              type="password"
              autoComplete="new-password"
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
            />
          </Field>
        )}
      </div>
      {error && (
        <p role="alert" className="alert">
          {error}
        </p>
      )}
      <div className="formfoot">
        <button type="button" disabled={saving} onClick={cancel}>
          Cancelar
        </button>
        <button className="primary" disabled={saving}>
          {editing ? "Save changes" : "Save profile"}
        </button>
      </div>
    </form>
  );
}
