import { useEffect, useState } from "react";
import { isPreview } from "./services";
import { DesktopService } from "../mygo";

export const nativeDesktop = !isPreview && !/Android|iPhone|iPad/.test(navigator.userAgent);

export function usePreference<T>(key: string, fallback: T) {
  const name = "mutag-" + key;
  const [value, set] = useState<T>(() => {
    try {
      const raw = localStorage.getItem(name);
      if (raw !== null) return JSON.parse(raw) as T;
    } catch { /* Private browsing or an older preference. */ }
    return fallback;
  });
  useEffect(() => {
    try { localStorage.setItem(name, JSON.stringify(value)); } catch { /* Session only. */ }
  }, [value, name]);
  useEffect(() => {
    const sync = (event: StorageEvent) => {
      if (event.storageArea !== localStorage || (event.key !== name && event.key !== null)) return;
      try { set(event.newValue === null ? fallback : JSON.parse(event.newValue) as T); }
      catch { /* Ignore malformed preferences from other windows. */ }
    };
    window.addEventListener("storage", sync);
    return () => window.removeEventListener("storage", sync);
  }, [name, fallback]);
  return [value, set] as const;
}

export function useLyricAlignment() {
  const [value, setValue] = usePreference("lyric-alignment", "center");
  return [value === "left" ? "left" : "center", setValue] as const;
}

export function useMedia(query: string) {
  const [active, set] = useState(() => matchMedia(query).matches);
  useEffect(() => {
    const mq = matchMedia(query);
    const update = () => set(mq.matches);
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, [query]);
  return active;
}

export function applyTheme(theme?: string) {
  if (!theme) {
    try { theme = localStorage.getItem("mutag-theme") ?? "system"; } catch { theme = "system"; }
  }
  document.documentElement.dataset.theme = theme;
}

export function useCommand(handle: (command: string) => void) {
  useEffect(() => {
    const listener = (e: Event) => handle((e as CustomEvent<string>).detail);
    window.addEventListener("mutag-command", listener);
    return () => window.removeEventListener("mutag-command", listener);
  }, [handle]);
}

export function command(action: string) {
  if (document.querySelector("dialog[open]:not(.tag-workspace)")) return;
  if (document.querySelector(".tag-workspace[open]") && !["inspector", "save", "undo"].includes(action)) return;
  window.dispatchEvent(new CustomEvent("mutag-command", { detail: action }));
}

export function reportDrafts(dirty: boolean) {
  if (nativeDesktop) void DesktopService.setDrafts(dirty);
}
