import { useState } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FolderOpen, FolderSearch, RefreshCw, ScanLine, MinusCircle } from "lucide-react";
import { ScanService, isPreview, type ScanEvent } from "../lib/services";
import { ScanService as nativeScan } from "../mygo";
import { IconButton, Modal, QueryState } from "../components/UI";
import { formatDate, statusLabel } from "../lib/format";

async function runBatch<T extends { path: string }>(items: T[], action: (item: T) => Promise<unknown>) {
  const errors: string[] = [];
  for (const item of items) {
    try { await action(item); }
    catch (error) { errors.push(item.path + "：" + String(error)); }
  }
  if (errors.length) throw new Error(errors.join("；"));
}

export function ScanPage() {
  const client = useQueryClient();
  const [path, setPath] = useState("");
  const roots = useQuery({ queryKey: ["roots"], queryFn: ScanService.listRoots });
  const { data: scans } = useQuery<Record<string, ScanEvent>>({
    queryKey: ["scan-events"], queryFn: skipToken, gcTime: Infinity,
  });
  const [removing, setRemoving] = useState<{ id: string; path: string }>();
  const remove = useMutation({
    mutationFn: (id: string) => nativeScan.removeRoot(id),
    onSuccess: (_, id) => {
      setRemoving(undefined);
      client.setQueryData<Record<string, ScanEvent>>(["scan-events"], old => {
        const next = { ...old };
        delete next[id];
        return next;
      });
      return client.invalidateQueries({ queryKey: ["roots"] });
    },
  });
  const directories = roots.data ?? [];
  const running = directories.filter(root => scans?.[root.id]?.status === "running");
  const scanning = running.length > 0;
  const directory = useMutation({
    mutationFn: async (action: "browse" | "add") => {
      const paths = action === "browse" ? await nativeScan.chooseDirectories() : [path.trim()];
      const existing = new Set(directories.map(root => root.path));
      const additions = [...new Set(paths)].filter(p => p && !existing.has(p)).map(path => ({ path }));
      await runBatch(additions, item => ScanService.addRoot(item.path));
      if (action === "add") setPath("");
    },
    onSettled: () => client.invalidateQueries({ queryKey: ["roots"] }),
  });
  const task = useMutation({
    mutationFn: () => scanning
      ? runBatch(running, root => ScanService.cancel(root.id))
      : runBatch(directories, root => ScanService.start(root.id)),
  });
  const busy = directory.isPending || task.isPending || remove.isPending;
  const locked = isPreview || busy || scanning;
  return <div className="page">
    <header className="page-header"><h1>扫描目录</h1></header>
    <section className="panel">
      <h2><label htmlFor="path">选择音乐目录</label></h2>
      <form className="inline-form" onSubmit={e => {
        e.preventDefault();
        if (!locked && path.trim()) directory.mutate("add");
      }}>
        <input id="path" spellCheck={false} placeholder="输入目录路径，按回车添加" value={path} disabled={locked}
          onChange={e => { setPath(e.target.value); directory.reset(); }} />
        {!!path.trim() && <button className="button secondary" type="submit" disabled={locked}>添加</button>}
        <button className="button secondary" type="button" onClick={() => directory.mutate("browse")} disabled={locked}>
          <FolderOpen size={16} />浏览
        </button>
      </form>
      {isPreview && <p className="preview-help">浏览器仅展示示例曲库。请在桌面版中选择本地目录。</p>}
      {directory.error && <p role="alert" className="error">{String(directory.error)}</p>}
    </section>
    <section className="panel">
      <div className="section-head"><h2>音乐目录 <small>{directories.length}</small></h2>
        <div className="section-head">
          <IconButton title="刷新目录" onClick={() => roots.refetch()}><RefreshCw size={16} className={roots.isFetching ? "spin" : ""} /></IconButton>
          <button className="button primary" disabled={isPreview || busy || !directories.length}
            onClick={() => task.mutate()}>
            <ScanLine size={16} />{scanning ? "取消扫描" : "开始扫描"}
          </button>
        </div>
      </div>
      {task.error && <p className="error" role="alert">{String(task.error)}</p>}
      <QueryState query={roots}>
        {directories.map(root => {
          const event = scans?.[root.id];
          const running = event?.status === "running";
          return <div className="job" key={root.id}>
            <FolderOpen size={21} />
            <div>
              <strong>{root.path}</strong>
              <p>{statusLabel(event?.status ?? root.status)} · {running ? event.done + " / " + (event.total || "…") :
                root.fileCount + " 个文件"}{root.lastScan && " · " + formatDate(root.lastScan)}</p>
              {running && <><progress aria-label="扫描进度" max={100} value={event.percent} /><small>{event.current}</small></>}
              {event?.status === "failed" && <p className="error" role="alert">{event.error}</p>}
            </div>
            {!isPreview && <IconButton disabled={locked} title="移除扫描目录"
              onClick={() => { remove.reset(); setRemoving(root); }}><MinusCircle size={16} /></IconButton>}
          </div>;
        })}
        {!directories.length && <div className="empty-state"><FolderSearch size={32} /><strong>尚未添加音乐目录</strong></div>}
      </QueryState>
    </section>
    {removing && <Modal title="移除扫描目录？" busy={remove.isPending} close={() => setRemoving(undefined)}>
      <p>{removing.path}</p><p>仅从扫描列表移除。已收录的歌曲和本地文件都会保留。</p>
      {remove.error && <p className="error" role="alert">{String(remove.error)}</p>}
      <div className="dialog-actions">
        <button className="button secondary" disabled={remove.isPending} onClick={() => setRemoving(undefined)}>取消</button>
        <button className="button primary" disabled={remove.isPending} onClick={() => remove.mutate(removing.id)}>移除目录</button>
      </div>
    </Modal>}
  </div>;
}
