type WindowAction = "mini" | "restore" | "minimize" | "pin" | "pinned";

export function WindowIcon({ name }: { name: WindowAction }) {
  const size = name === "mini" ? 21 : 18;
  return <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" fill="none"
    stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
    {name === "mini" && <>
      <rect x="2" y="4" width="20" height="16" rx="3" />
      <rect x="11" y="10.5" width="8" height="6.5" rx="1.4" fill="currentColor" stroke="none" />
    </>}
    {name === "restore" && <>
      <path d="M8 14.5H5.5A2.5 2.5 0 0 1 3 12V5.5A2.5 2.5 0 0 1 5.5 3h10A2.5 2.5 0 0 1 18 5.5V7" />
      <rect x="8" y="9" width="13" height="11.5" rx="2.5" />
    </>}
    {name === "minimize" && <path d="M5 16h14" />}
    {(name === "pin" || name === "pinned") && <g transform={name === "pin" ? "rotate(36 12 12)" : undefined}>
      <path d="M7 3.5h10M12 14.5V21" />
      <path d="M8.6 3.5l-.8 7-2.3 2.4v1.6h13v-1.6l-2.3-2.4-.8-7Z" fill={name === "pinned" ? "currentColor" : "none"} />
    </g>}
  </svg>;
}
