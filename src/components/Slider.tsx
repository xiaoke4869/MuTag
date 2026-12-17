import { useEffect, useState, type CSSProperties } from "react";

export function Slider({ title, value, max, step, commit, disabled }: {
  title: string; value: number; max: number; step: number;
  commit: (v: number) => void; disabled?: boolean;
}) {
  const [draft, setDraft] = useState<number>();
  const val = draft ?? value;
  // Keep IPC calls out of the high-frequency pointer move path.
  useEffect(() => {
    if (draft === undefined) return;
    const timer = setTimeout(() => { commit(draft); setDraft(undefined); }, 120);
    return () => clearTimeout(timer);
  }, [draft, commit]);
  return <input type="range" min={0} max={max || 1} step={step} aria-label={title}
    value={val} disabled={disabled} onChange={e => setDraft(e.target.valueAsNumber)}
    style={{ "--range-fill": Math.min(100, val / (max || 1) * 100) + "%" } as CSSProperties} />;
}
