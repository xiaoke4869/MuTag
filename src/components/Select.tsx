import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Check, ChevronDown } from "lucide-react";

type Props = {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (value: string) => void;
  id?: string;
  icon?: ReactNode;
  highlight?: boolean;
  showValue?: boolean;
};

export function Select({ label, value, options, onChange, id, icon, highlight, showValue }: Props) {
  const listId = useId();
  const button = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const search = useRef({ text: "", time: 0 });
  const [cursor, setCursor] = useState<number | null>(null);
  const selected = options.findIndex(item => item.value === value);
  const current = options[selected]?.label ?? value;
  const open = cursor !== null && options.length > 0;
  const active = Math.min(cursor ?? Math.max(selected, 0), options.length - 1);

  useLayoutEffect(() => {
    if (!open) return;
    const trigger = button.current!;
    const menu = list.current!;
    const rect = trigger.getBoundingClientRect();
    const margin = 8;
    // Long labels can expand past a compact trigger. Wide forms keep the full field width.
    menu.style.minWidth = Math.min(innerWidth - margin * 2, Math.max(144, rect.width)) + "px";
    const width = menu.getBoundingClientRect().width;
    const below = innerHeight - rect.bottom - margin;
    const above = rect.top - margin;
    const up = below < menu.offsetHeight + 5 && above > below;
    menu.style.left = Math.max(margin, Math.min(rect.left, innerWidth - width - margin)) + "px";
    menu.style.maxHeight = Math.min(320, (up ? above : below) - 5) + "px";
    menu.style.top = (up ? rect.top - menu.offsetHeight - 5 : rect.bottom + 5) + "px";

    const close = () => setCursor(null);
    const outside = (event: Event) => {
      const target = event.target as Node;
      if (!trigger.contains(target) && !menu.contains(target)) close();
    };
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("scroll", outside, true);
    window.addEventListener("blur", close);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("scroll", outside, true);
      window.removeEventListener("blur", close);
      window.removeEventListener("resize", close);
    };
  }, [open, options.length]);

  useLayoutEffect(() => {
    list.current?.children[active]?.scrollIntoView({ block: "nearest" });
  }, [active, open]);

  function choose(index: number) {
    const item = options[index];
    setCursor(null);
    if (item && item.value !== value) onChange(item.value);
  }

  function keyDown(e: KeyboardEvent<HTMLButtonElement>) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.nativeEvent.isComposing) return;
    const last = options.length - 1;
    switch (e.key) {
      case "ArrowDown": setCursor(Math.min(last, active + 1)); break;
      case "ArrowUp": setCursor(Math.max(0, active - 1)); break;
      case "Home": setCursor(0); break;
      case "End": setCursor(last); break;
      case "Enter": case " ":
        if (open) choose(active);
        else setCursor(active);
        break;
      case "Escape":
        if (!open) return;
        setCursor(null);
        break;
      default: {
        if (e.key.length !== 1) return;
        const text = (e.timeStamp - search.current.time < 600 ? search.current.text : "") + e.key.toLowerCase();
        search.current = { text, time: e.timeStamp };
        const match = options.findIndex(item => item.label.toLowerCase().startsWith(text));
        if (match >= 0) setCursor(match);
      }
    }
    e.preventDefault();
    e.stopPropagation();
  }

  return <>
    <button ref={button} id={id} type="button" role="combobox" aria-label={label} aria-description={current}
      aria-expanded={open} aria-controls={open ? listId : undefined}
      aria-activedescendant={open ? listId + "-" + active : undefined}
      className={icon ? "icon-button tool-select" + (highlight ? " highlight" : "") : "select-trigger"}
      title={icon ? label + " · " + current : current} disabled={!options.length}
      onBlur={() => setCursor(null)} onKeyDown={keyDown}
      onClick={e => {
        e.currentTarget.focus({ preventScroll: true });
        setCursor(open ? null : active);
      }}>
      {icon}
      {(!icon || showValue) && <span>{current}</span>}
      {!icon && <ChevronDown size={15} aria-hidden="true" />}
    </button>
    {open && createPortal(
      <div className="select-list" id={listId} role="listbox" aria-label={label} ref={list}
        onMouseDown={e => e.preventDefault()}>
        {options.map((item, index) =>
          <div key={item.value} role="option" id={listId + "-" + index} aria-selected={selected === index}
            className={index === active ? "active" : ""} onClick={() => choose(index)}
            onPointerMove={e => { if (e.pointerType === "mouse") setCursor(index); }}>
            <span>{item.label}</span>{index === selected && <Check size={15} aria-hidden="true" />}
          </div>)}
      </div>,
      // Keep the popup inside the active modal's focus boundary, outside scrolling fields.
      button.current?.closest("dialog") ?? document.body,
    )}
  </>;
}
