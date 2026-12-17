import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ScanService } from "../mygo";
import { applyTheme, useCommand, useLyricAlignment, usePreference } from "../lib/desktop";
import { FolderOpen, Save, Monitor, Database, Tags, SlidersHorizontal, Info, PictureInPicture2, Play } from "lucide-react";
import { miniLyricEffect, miniLyricEffects } from "../lib/mini-lyrics-motion";
import { miniBackground, miniBackgrounds } from "../lib/mini-player-settings";
import { Select } from "../components/Select";
import { QueryState } from "../components/UI";
import { SettingsService, SystemService, isPreview, type AppSettings } from "../lib/services";

const sections = [
  { id: "playback", label: "播放", short: "播放", icon: Play },
  { id: "appearance", label: "外观", short: "外观", icon: Monitor },
  { id: "mini-player", label: "歌词小窗", short: "小窗", icon: PictureInPicture2, Play },
  { id: "menubar", label: "菜单栏", short: "菜单栏", icon: SlidersHorizontal },
  { id: "directory", label: "下载目录", short: "下载", icon: FolderOpen },
  { id: "providers", label: "标签来源", short: "来源", icon: Database },
  { id: "writing", label: "标签写入", short: "写入", icon: Tags },
  { id: "advanced", label: "预留偏好", short: "偏好", icon: SlidersHorizontal },
  { id: "about", label: "关于 MuTag", short: "关于", icon: Info },
];

function SettingsNav({ scroll, ready, mac }: { mac: boolean; scroll: RefObject<HTMLDivElement | null>; ready: boolean }) {
  const [active, setActive] = useState("playback");
  const nav = useRef<HTMLElement>(null);
  useEffect(() => {
    const root = scroll.current!;
    const groups = [...root.querySelectorAll<HTMLElement>("section[id]")].reverse();
    function sync() {
      const top = root.getBoundingClientRect().top + 24;
      const current = groups.find(group => group.getBoundingClientRect().top <= top);
      setActive(current?.id ?? "playback");
    }
    const observer = new ResizeObserver(sync);
    groups.forEach(group => observer.observe(group));
    root.addEventListener("scroll", sync);
    sync();
    return () => {
      observer.disconnect();
      root.removeEventListener("scroll", sync);
    };
  }, [scroll, ready, mac]);
  useLayoutEffect(() => {
    nav.current?.querySelector("[aria-current]")?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [active]);

  return <nav ref={nav} className="settings-nav" aria-label="设置分区">
    {sections.filter(s => s.id !== "menubar" || mac).map(({ id, label, short, icon: Icon }) =>
      <button key={id} type="button" aria-current={active === id ? "location" : undefined}
        aria-label={label} title={label} aria-controls={id} disabled={!ready && !["appearance", "mini-player", "about"].includes(id)}
        onClick={() => document.getElementById(id)?.scrollIntoView({ block: "start" })}>
        <Icon size={16} aria-hidden="true" /><span>{label}</span><span className="short">{short}</span>
      </button>)}
  </nav>;
}

export function SettingsPage() {
  const scroll = useRef<HTMLDivElement>(null);
  const page = useRef<HTMLFormElement>(null);
  useCommand(action => { if (action === "save") page.current?.requestSubmit(); });
  const client = useQueryClient();
  const settings = useQuery({ queryKey: ["settings"], queryFn: SettingsService.get });
  const info = useQuery({ queryKey: ["system"], queryFn: SystemService.info });
  const [draft, setDraft] = useState<AppSettings>();
  const [theme, setTheme] = useState(document.documentElement.dataset.theme || "system");
  const [lyricAlignment, setLyricAlignment] = useLyricAlignment();
  const form = draft ?? settings.data;
  const mac = !isPreview && info.data?.os === "darwin";
  const save = useMutation({
    mutationFn: async (value: AppSettings) => {
      await SettingsService.save(value);
      return SettingsService.get();
    },
    onSuccess: value => {
      client.setQueryData(["settings"], value);
      client.invalidateQueries({ queryKey: ["candidates"] });
      client.invalidateQueries({ queryKey: ["lyrics"] });
      setDraft(undefined);
    },
  });
  function update(patch: Partial<AppSettings>) {
    if (form) setDraft({ ...form, ...patch });
    save.reset();
  }

  const choose = useMutation({
    mutationFn: () => ScanService.chooseDirectory(),
    onSuccess: downloadDir => { if (downloadDir) update({ downloadDir }); },
  });

  return <form className="settings" ref={page} onSubmit={e => {
    e.preventDefault();
    if (draft && !save.isPending && !choose.isPending) save.mutate(draft);
  }}>
    <header className="page-header">
      <h1>设置</h1>
      {draft && !save.isPending && <small>有未保存的更改</small>}
      {save.isSuccess && <small className="success" role="status">{isPreview ? "已保存" : "设置已保存"}</small>}
      <button className="button primary" disabled={!draft || save.isPending || choose.isPending}>
        <Save size={16} />{save.isPending ? "保存中…" : "保存设置"}
      </button>
    </header>
    {save.error && <div role="alert" className="banner error">{String(save.error)}</div>}
    <SettingsNav mac={mac} scroll={scroll} ready={!!form && !settings.error} />
    <div className="settings-scroll" ref={scroll}>
      {form && <section id="playback" className="settings-section">
        <h2>播放</h2>
        <label className="provider"><span><strong>播放高光片段</strong><small>所有播放模式生效；未标记的歌曲完整播放。</small></span>
          <input type="checkbox" role="switch" checked={form.playHighlights} onChange={e => update({ playHighlights: e.target.checked })} />
        </label>
      </section>}
      <section id="appearance">
        <h2>外观</h2>
        <div className="setting-field">
          <label htmlFor="theme">界面主题</label>
          <Select id="theme" label="界面主题" value={theme} onChange={value => {
            setTheme(value);
            applyTheme(value);
            try { localStorage.setItem("mutag-theme", value); } catch { /* Session only. */ }
          }} options={[
            { value: "system", label: "跟随系统" }, { value: "light", label: "浅色" }, { value: "dark", label: "深色" },
          ]} />
        </div>
        <div className="setting-field">
          <label htmlFor="lyric-alignment">歌词对齐方式</label>
          <Select id="lyric-alignment" label="歌词对齐方式" value={lyricAlignment} onChange={setLyricAlignment}
            options={[{ value: "center", label: "居中" }, { value: "left", label: "左对齐" }]} />
        </div>
      </section>
      <MiniPlayerSettings />
      <QueryState query={settings}>
        {form && <fieldset disabled={save.isPending}>
          {mac && <MenuBarSettings value={form.menuBar} change={menuBar => update({ menuBar })} />}
          <section id="directory">
            <h2><label htmlFor="download-dir">下载目录</label></h2>
            <p>留空使用 ~/Download，保存后对新任务生效。</p>
            <div className="inline-form">
              <input id="download-dir" value={form.downloadDir} placeholder="~/Download" spellCheck={false}
                onChange={e => update({ downloadDir: e.target.value })} />
              <button type="button" className="button secondary" disabled={isPreview || choose.isPending} onClick={() => choose.mutate()}>
                <FolderOpen size={16} />浏览
              </button>
            </div>
            {choose.error && <p role="alert" className="error">{String(choose.error)}</p>}
          </section>
          <section id="providers">
            <h2>标签来源</h2>
            <p>{isPreview ? "浏览器仅提供离线示例，设置在当前页面有效。" : "编辑时会向已启用的服务发送曲名、艺术家等信息，用于查询标签和歌词。"}</p>
            {form.providers?.map(provider => <label className="provider" key={provider.id}>
              <span><strong>{provider.name}</strong>
                <small>{provider.id === "netease" ? "实验性公开接口，查询标签、封面和歌词。请仅在有权使用时启用。" :
                  provider.id === "lrclib" ? "在歌词面板预览同步歌词或纯文本" :
                  provider.id === "coverart" ? "显示 MusicBrainz 对应发行版的封面" :
                  provider.id === "musicbrainz" ? "查询歌曲标签、发行版和曲目顺序" : provider.baseUrl}</small>
              </span>
              <input aria-label={provider.name} type="checkbox" role="switch"
                checked={provider.enabled} onChange={e =>
                  update({ providers: form.providers.map(p => p.id === provider.id ? { ...p, enabled: e.target.checked } : p) })} />
            </label>)}
          </section>
          <section id="writing">
            <h2>标签写入</h2>
            <p>首次预览按此策略填入。点击匹配结果可预览替换，保存时只写入当前页的改动。每首歌可撤销本次运行内的最近一次标签写入。</p>
            <div className="setting-field">
              <label htmlFor="write-policy">默认写入策略</label>
              <Select id="write-policy" label="默认写入策略" value={form.writePolicy}
                onChange={writePolicy => update({ writePolicy })}
                options={[{ value: "fill-empty", label: "只填空字段" }, { value: "overwrite", label: "允许覆盖已有字段" }]} />
            </div>
            <label className="setting-field">批量匹配最低分
              <span className="score">
                <input type="range" min={0.5} max={1} step={0.01} value={form.autoApplyScore}
                  style={{ "--range-fill": (form.autoApplyScore - 0.5) * 200 + "%" } as CSSProperties}
                  onChange={e => update({ autoApplyScore: Number(e.target.value) })} />
                {Math.round(form.autoApplyScore * 100)}%
              </span>
            </label>
            <label className="check-row"><input type="checkbox" checked={form.writeLrc}
              onChange={e => update({ writeLrc: e.target.checked })} />同步歌词默认另存同名 .lrc</label>
          </section>
          <section id="advanced">
            <h2>预留偏好</h2>
            <p>以下设置仅保存偏好。当前写入使用 ID3v2.3 和原尺寸封面。标签仍需手动审核。</p>
            <div className="setting-field">
              <label htmlFor="id3">ID3 版本</label>
              <Select id="id3" label="ID3 版本" value={form.id3Version} onChange={id3Version => update({ id3Version })}
                options={[{ value: "2.3", label: "ID3v2.3" }, { value: "2.4", label: "ID3v2.4" }]} />
            </div>
            <label className="setting-field">封面最长边（px）<input type="number" min={300} max={3000} value={form.coverMaxSize}
              onChange={e => update({ coverMaxSize: Number(e.target.value) })} /></label>
            <label className="setting-field">并发任务数<input type="number" min={1} max={16} value={form.concurrency}
              onChange={e => update({ concurrency: Number(e.target.value) })} /></label>
          </section>
        </fieldset>}
      </QueryState>
      <section id="about">
        <h2>关于 MuTag</h2>
        <QueryState query={info}>
          {info.data && <dl className="facts">
            <div><dt>版本</dt><dd>{info.data.appVersion}</dd></div>
            <div><dt>平台</dt><dd>{info.data.os} · {info.data.arch}</dd></div>
            <div><dt>存储</dt><dd>{isPreview ? "示例数据" : info.data.storage === "sqlite" ? "SQLite" : "内存模式"}</dd></div>
            {!isPreview && <>
              <div><dt>Go</dt><dd>{info.data.goVersion}</dd></div>
              <div><dt>用户数据</dt><dd>{info.data.userData}</dd></div>
              <div><dt>缓存</dt><dd>{info.data.cache}</dd></div>
            </>}
          </dl>}
        </QueryState>
      </section>
    </div>
  </form>;
}

const menuWidths = [[140, "紧凑"], [200, "标准"], [280, "宽松"]] as const;

function MiniPlayerSettings() {
  const [effect, setEffect] = usePreference<string>("mini-lyrics-effect", "focus-original");
  const [background, setBackground] = usePreference("mini-background", true);
  const [style, setStyle] = usePreference<string>("mini-background-style", "flow");
  return <section id="mini-player">
    <h2>歌词小窗</h2>
    <p>更改后立即生效，并同步到已打开的小窗。</p>
    <div className="setting-field">
      <label htmlFor="mini-lyrics-effect">歌词动画</label>
      <Select id="mini-lyrics-effect" label="小窗歌词动画" value={miniLyricEffect(effect)} onChange={setEffect}
        options={miniLyricEffects.map(option => ({ value: option.id, label: option.name }))} />
    </div>
    <label className="provider">
      <span><strong>显示小窗背景</strong><small>关闭后显示透明歌词，鼠标移入仍可控制播放。</small></span>
      <input type="checkbox" role="switch" aria-label="显示小窗背景" checked={background}
        onChange={e => setBackground(e.target.checked)} />
    </label>
    {background && <div className="setting-field">
      <label htmlFor="mini-background-style">背景效果</label>
      <Select id="mini-background-style" label="小窗背景效果" value={miniBackground(style)} onChange={setStyle}
        options={[...miniBackgrounds]} />
    </div>}
  </section>;
}

function MenuBarSettings({ value, change }: {
  value: AppSettings["menuBar"];
  change: (next: AppSettings["menuBar"]) => void;
}) {
  return <section id="menubar">
    <h2>菜单栏</h2>
    <label className="provider">
      <span><strong>在菜单栏显示播放器</strong>
        <small>默认显示歌词，移入指针可控制播放。点击 MuTag 图标返回主窗口。</small>
      </span>
      <input type="checkbox" role="switch" aria-label="在菜单栏显示播放器" checked={value.enabled}
        onChange={e => change({ ...value, enabled: e.target.checked })} />
    </label>
    {value.enabled && <>
      <label className="provider">
        <span><strong>关闭窗口后继续在菜单栏运行</strong>
          <small>保留播放和编辑草稿。点击程序坞图标可恢复窗口，按 ⌘ Q 退出 MuTag。</small>
        </span>
        <input type="checkbox" role="switch" aria-label="关闭窗口后继续在菜单栏运行" checked={value.keepRunning}
          onChange={e => change({ ...value, keepRunning: e.target.checked })} />
      </label>
      <div className="setting-field">
        <label htmlFor="menu-mode">显示内容</label>
        <Select id="menu-mode" label="显示内容" value={value.mode} onChange={mode => change({ ...value, mode })}
          options={[{ value: "both", label: "悬停显示播控" }, { value: "lyrics", label: "仅歌词" }, { value: "controls", label: "仅按钮" }]} />
      </div>
      {value.mode !== "controls" && <>
        <div className="setting-field">
          <label htmlFor="menu-width">歌词宽度</label>
          <div>
            <div className="segments menu-widths" role="group" aria-label="歌词宽度预设">
              {menuWidths.map(([width, label]) => <button key={width} type="button"
                title={width + " pt"} aria-pressed={value.width === width}
                onClick={() => change({ ...value, width })}>{label}</button>)}
            </div>
            <div className="score">
              <input id="menu-width" type="range" min={100} max={360} step={10} value={value.width}
                aria-valuetext={value.width + " pt"}
                style={{ "--range-fill": (value.width - 100) / 260 * 100 + "%" } as CSSProperties}
                onChange={e => change({ ...value, width: Number(e.target.value) })} />
              <output htmlFor="menu-width">{value.width} pt</output>
            </div>
          </div>
        </div>
        <div className="setting-field">
          <label htmlFor="menu-fallback">无同步歌词时</label>
          <Select id="menu-fallback" label="无同步歌词时" value={value.titleOnly ? "title" : "both"}
            onChange={v => change({ ...value, titleOnly: v === "title" })}
            options={[{ value: "both", label: "歌名和歌手" }, { value: "title", label: "仅歌名" }]} />
        </div>
        <label className="check-row"><input type="checkbox" checked={value.scrollLong}
          onChange={e => change({ ...value, scrollLong: e.target.checked })} />长歌词横向滚动</label>
        <div className="setting-field">
          <label htmlFor="menu-animation">换句动画</label>
          <Select id="menu-animation" label="换句动画" value={value.animation === "fade" && !value.fade ? "none" : (value.animation || (value.fade ? "fade" : "none"))}
            onChange={animation => change({ ...value, animation, fade: animation === "fade" })}
            options={[{ value: "fade", label: "淡入淡出" }, { value: "bounce", label: "逐字弹跳" },
              { value: "focus", label: "柔焦浮现" },
              { value: "slide", label: "上移淡入" }, { value: "none", label: "无动画" }]} />
        </div>
        <label className="check-row"><input type="checkbox" checked={value.translation}
          onChange={e => change({ ...value, translation: e.target.checked })} />双语歌词优先显示第二行</label>
        <label className="check-row"><input type="checkbox" checked={value.hidePaused}
          onChange={e => change({ ...value, hidePaused: e.target.checked })} />暂停时隐藏歌词</label>
      </>}
    </>}
  </section>;
}
