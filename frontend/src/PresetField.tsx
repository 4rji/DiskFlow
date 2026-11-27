import { useState } from "react";

const KiB = 1024;
const MiB = KiB ** 2;
const GiB = KiB ** 3;

const scales: Record<string, number> = { B: 1, KB: KiB, MB: MiB, GB: GiB };
const choices = {
  Size: [1, 10, 100, 500, 1024, 5120, 10240, 51200].map((n) => n * MiB),
  Block: [4, 16, 64, 128, 512, 1024, 4096].map((n) => n * KiB),
  Threads: [1, 2, 4, 8],
  Seconds: [0, 10, 30, 60],
};
type Setting = keyof typeof choices;

const titles: Record<Setting, string> = {
  Size: "Working set",
  Block: "Block size",
  Threads: "Workers",
  Seconds: "Duration per iteration",
};

function sizeLabel(bytes: number) {
  for (const unit of ["GB", "MB", "KB"]) {
    if (bytes >= scales[unit] && bytes % scales[unit] === 0)
      return `${bytes / scales[unit]} ${unit}`;
  }
  return `${bytes} B`;
}

function parseSize(text: string) {
  const match = /^(\d+(?:[.,]\d+)?)\s*(B|[KMG]I?B)?$/i.exec(text.trim());
  if (!match) return NaN;
  const unit = (match[2] || "B").toUpperCase().replace("I", "");
  return Number(match[1].replace(",", ".")) * scales[unit];
}

export function PresetField({
  setting,
  value,
  onChange,
  help,
}: {
  help: string;
  setting: Setting;
  value: number;
  onChange: (value: number) => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const isSize = setting === "Size" || setting === "Block";
  const options = choices[setting];
  const custom = draft !== null || !options.includes(value);
  const text = draft ?? (isSize ? sizeLabel(value) : String(value));
  const max = { Size: 2 ** 50, Block: 64 * MiB, Threads: 128, Seconds: 86400 }[
    setting
  ];
  const min = setting === "Seconds" ? 0 : 1;
  function parse(text: string): number | undefined {
    const amount = isSize ? parseSize(text) : Number(text);
    if (
      text.trim() &&
      Number.isSafeInteger(amount) &&
      amount >= min &&
      amount <= max
    )
      return amount;
  }
  function label(n: number) {
    if (isSize) return sizeLabel(n);
    if (setting === "Seconds") return n ? `${n} s` : "One pass";
    return String(n);
  }
  const message = isSize
    ? `Enter a size between 1 B and ${sizeLabel(max)}, using B, KB, MB or GB.`
    : `Enter a whole number from ${min} to ${max}.`;

  return (
    <fieldset className="preset-field">
      <legend>{titles[setting]}</legend>
      <div className="preset-options">
        {options.map((n) => (
          <button
            key={n}
            type="button"
            aria-pressed={!custom && n === value}
            onClick={() => {
              setDraft(null);
              onChange(n);
            }}
          >
            {label(n)}
          </button>
        ))}
        <button
          type="button"
          aria-pressed={custom}
          onClick={() => setDraft(text)}
        >
          Custom
        </button>
      </div>
      {custom && (
        <input
          aria-label={`Custom ${titles[setting].toLowerCase()}`}
          type={isSize ? "text" : "number"}
          required
          placeholder={
            isSize
              ? setting === "Size"
                ? "e.g. 1.5 GB"
                : "e.g. 32 KB"
              : undefined
          }
          ref={(el) => {
            el?.setCustomValidity(parse(text) === undefined ? message : "");
          }}
          value={text}
          onChange={(e) => {
            const next = e.target.value;
            setDraft(next);
            const amount = parse(next);
            if (amount !== undefined) onChange(amount);
          }}
        />
      )}
      <small className="field-help">{help}</small>
    </fieldset>
  );
}
