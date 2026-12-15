import { useEffect, useState } from "react";
import { Link, Outlet, useLocation, useSearch, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { Disc3, Download, FolderSearch, PanelLeft, Music2, Settings, UsersRound } from "lucide-react";
import { PlayerBar } from "./PlayerBar";
import { events as nativeEvents } from "../mygo";
import { command, useCommand, useMedia, usePreference } from "../lib/desktop";
import { Divider, IconButton } from "./UI";
import { events, isPreview, type ScanEvent } from "../lib/services";

const views = [
  { view: undefined, label: "全部歌曲", icon: Music2 },
  { view: "albums", label: "专辑", icon: Disc3 },
  { view: "artists", label: "艺术家", icon: UsersRound },
] as const;
const tools = [
  { to: "/scan", label: "扫描目录", icon: FolderSearch },
  { to: "/downloads", label: "下载管理", icon: Download },
] as const;

function Sidebar({ toggle }: { toggle: () => void }) {
  const path = useLocation({ select: s => s.pathname });
  const { view } = useSearch({ strict: false });
  return <>
    <div className="sidebar-top">
      <IconButton title="收起侧栏" onClick={toggle}><PanelLeft size={17} /></IconButton>
    </div>
    <nav aria-label="主导航">
      <div className="nav-label">音乐库</div>
      {views.map(({ view: key, label, icon: Icon }) =>
        <Link key={label} to="/" search={{ view: key }} className={"nav-item " + (path === "/" && view === key ? "active" : "")}
          activeOptions={{ exact: true, explicitUndefined: true }}>
          <Icon size={17} aria-hidden="true" /><span>{label}</span>
        </Link>)}
      <div className="nav-label">管理</div>
      {tools.map(({ to, label, icon: Icon }) =>
        <Link key={to} to={to} className="nav-item" activeProps={{ className: "active" }}>
          <Icon size={17} aria-hidden="true" /><span>{label}</span>
        </Link>)}
    </nav>
    <Link to="/settings" className="nav-item settings-link" activeProps={{ className: "active" }}>
      <Settings size={17} /><span>设置</span>
    </Link>
  </>;
}

export function AppShell() {
  const client = useQueryClient();
  const navigate = useNavigate();
  const narrow = useMedia("(max-width: 1109px)");
  const mobile = useMedia("(max-width: 760px)");
  const [side, setSide] = usePreference("sidebar", true);
  const [expanded, setExpanded] = useState(false);
  const [smallSide, setSmallSide] = useState(false);
  const [width, setWidth] = usePreference("sidebar-width", 196);
  const visible = mobile || (narrow ? smallSide : side);
  const toggle = () => narrow ? setSmallSide(v => !v) : setSide(v => !v);
  useCommand(action => {
    if (action === "sidebar") toggle();
    if (action === "settings") void navigate({ to: "/settings" });
    if (action === "scan" || action === "downloads") void navigate({ to: action === "scan" ? "/scan" : "/downloads" });
    if (action === "songs" || action === "albums" || action === "artists") {
      void navigate({ to: "/", search: { view: action === "songs" ? undefined : action } });
    }
    if (action === "search") {
      const current = document.querySelector<HTMLInputElement>(".search-box input");
      if (current) { current.select(); return; }
      void navigate({ to: "/" }).then(() => requestAnimationFrame(() =>
        document.querySelector<HTMLInputElement>(".search-box input")?.select()));
    }
  });
  useEffect(() => {
    function keys(e: KeyboardEvent) {
      if (e.defaultPrevented || e.isComposing || document.querySelector("dialog[open]")) return;
      const editing = (e.target as HTMLElement)?.closest("input,[role=combobox],textarea,[contenteditable]");
      const actions: Record<string, string> = {
        ",": "settings", i: "inspector", s: e.ctrlKey && e.metaKey ? "sidebar" : "save",
        o: "scan", "1": "songs", "2": "albums", "3": "artists",
      };
      if (!editing && !e.shiftKey && document.querySelector(".track-scroll")) {
        actions.a = "select-all";
        actions.z = "undo";
      }
      const action = e.metaKey || e.ctrlKey ? actions[e.key.toLowerCase()] :
        e.code === "Space" && !editing && !(e.target as HTMLElement)?.closest("button,a") ? "play" : undefined;
      if (action) { e.preventDefault(); command(action); }
    }
    window.addEventListener("keydown", keys);
    const off = !isPreview && nativeEvents.command.on(command);
    return () => { window.removeEventListener("keydown", keys); if (off) off(); };
  }, [client]);
  const path = useLocation({ select: s => s.pathname });
  useEffect(() => { document.getElementById("main-content")?.scrollTo(0, 0); }, [path]);
  useEffect(() => {
    const refresh = () => client.invalidateQueries({ queryKey: ["tracks"] });
    const offLibrary = events.library.on(() => { void refresh(); });
    const offScan = events.scan.on(event => {
      client.setQueryData<Record<string, ScanEvent>>(["scan-events"], old => ({ ...old, [event.rootId]: event }));
      if (event.status !== "running") {
        void refresh();
        client.invalidateQueries({ queryKey: ["roots"] });
      }
    });
    const offDownload = events.download.on(() => client.invalidateQueries({ queryKey: ["downloads"] }));
    return () => { offLibrary(); offScan(); offDownload(); };
  }, [client]);

  return <div className={"app-shell" + (!isPreview && /Mac/.test(navigator.platform) ? " mac-window" : "")}
    onContextMenu={e => e.preventDefault()}>
    <a inert={expanded} className="skip-link" href="#main-content">跳至主内容</a>
    {visible ? <aside inert={expanded} className="sidebar" style={{ width: mobile ? "100%" : width }}>
      <Sidebar toggle={toggle} />
      {!mobile && <Divider label="侧栏宽度" width={width} resize={setWidth} min={154} max={270} />}
    </aside> : <IconButton inert={expanded} title="显示侧栏" className="reopen" onClick={toggle}><PanelLeft size={17} /></IconButton>}
    <main inert={expanded} id="main-content" tabIndex={-1}><Outlet /></main>
    <PlayerBar expanded={expanded} setExpanded={setExpanded} />
  </div>;
}
