import { useEffect, useRef, type MouseEvent as ReactMouseEvent } from "react";
import type { Track } from "../lib/services";

export type SelectRange = (start: number, end: number, base?: Set<string>) => void;

export function useSongMarquee(rows: Track[], rowHeight: number, selected: Set<string>, checks: boolean, selectRange: SelectRange) {
  const box = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const cancel = useRef<() => void>(null);
  const dragged = useRef(false);
  useEffect(() => () => cancel.current?.(), [rows, rowHeight]);

  function onMouseDown(e: ReactMouseEvent<HTMLDivElement>) {
    cancel.current?.();
    dragged.current = false;
    if (e.button !== 0 || (e.target as Element).closest(".table-head, .song-number, .song-more, input")) return;
    const scroll = e.currentTarget;
    const bounds = scroll.getBoundingClientRect();
    const top = scroll.querySelector(".table-head")!.getBoundingClientRect().bottom;
    const bottom = bounds.top + scroll.clientHeight;
    const right = bounds.left + scroll.clientWidth;
    if (e.clientY < top || e.clientY >= bottom || e.clientX >= right) return;

    // Index in the full list, even after the starting row has scrolled out of the DOM.
    const origin = e.clientY - list.current!.getBoundingClientRect().top;
    const first = Math.floor(origin / rowHeight);
    const base = e.metaKey || e.ctrlKey || checks ? selected : undefined;
    const rectangle = box.current!;
    let x = e.clientX, y = e.clientY;
    let frame = 0;
    let last: number | undefined;
    function draw() {
      const listTop = list.current!.getBoundingClientRect().top;
      const startY = Math.max(top, Math.min(bottom, listTop + origin));
      const endY = Math.max(top, Math.min(bottom, y));
      const endX = Math.max(bounds.left, Math.min(right, x));
      rectangle.hidden = false;
      rectangle.style.left = Math.min(e.clientX, endX) - bounds.left + "px";
      rectangle.style.top = Math.min(startY, endY) - bounds.top + "px";
      rectangle.style.width = Math.max(2, Math.abs(e.clientX - endX)) + "px";
      rectangle.style.height = Math.max(2, Math.abs(startY - endY)) + "px";
      const end = Math.floor((endY - listTop) / rowHeight);
      if (last !== end) {
        last = end;
        selectRange(first, end, base);
      }
    }
    function autoScroll() {
      const step = y < top + 20 ? -12 : y > bottom - 20 ? 12 : 0;
      const before = scroll.scrollTop;
      if (!step) return;
      scroll.scrollTop += step;
      if (scroll.scrollTop !== before) {
        draw();
        frame = requestAnimationFrame(autoScroll);
      }
    }
    function move(event: MouseEvent) {
      if (!(event.buttons & 1)) return finish();
      x = event.clientX;
      y = event.clientY;
      if (!dragged.current) {
        if (Math.hypot(x - e.clientX, y - e.clientY) < 5) return;
        dragged.current = true;
        scroll.focus({ preventScroll: true });
        scroll.addEventListener("scroll", draw);
      }
      draw();
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(autoScroll);
    }
    function finish() {
      cancelAnimationFrame(frame);
      rectangle.hidden = true;
      scroll.removeEventListener("scroll", draw);
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", finish);
      window.removeEventListener("blur", finish);
      cancel.current = null;
    }
    cancel.current = finish;
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", finish);
    window.addEventListener("blur", finish);
  }
  function preventDragClick(e: ReactMouseEvent) {
    if (dragged.current && e.detail) {
      e.preventDefault();
      e.stopPropagation();
    }
  }
  return { box, list, cancel, onMouseDown, preventDragClick };
}
