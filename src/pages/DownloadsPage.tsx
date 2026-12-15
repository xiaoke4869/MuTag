import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, History } from "lucide-react";
import { MusicSearch } from "../components/MusicSearch";
import { DownloadService, SettingsService, isPreview, type DownloadJob } from "../lib/services";
import { formatBytes, statusLabel } from "../lib/format";
import { DownloadService as nativeDownload } from "../mygo";
import { Modal, QueryState } from "../components/UI";

function validLink(value: string) {
  try {
    const url = new URL(value);
    return ["http:", "https:"].includes(url.protocol) && /\.(mp3|flac|wav|ogg|aif|aiff|m4a|mp4|opus|ape|wv|dsf|dff)$/i.test(url.pathname);
  } catch { return false; }
}

export function DownloadsPage() {
  const client = useQueryClient();
  const [url, setUrl] = useState("");
  const [invalid, setInvalid] = useState(false);
  const [direct, setDirect] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const settings = useQuery({ queryKey: ["settings"], queryFn: SettingsService.get, enabled: showHistory });
  const directory = settings.data?.downloadDir;
  const downloads = useQuery({ queryKey: ["downloads"], queryFn: DownloadService.list });
  const jobs = downloads.data ?? [];
  const queued = jobs.filter(isQueued);
  const queuedSongs = new Set(queued.filter(job => job.kind === "music").map(job => job.url.slice(job.url.lastIndexOf("/") + 1)));
  const add = useMutation({
    mutationFn: (link: string) => DownloadService.add(link),
    onSuccess: () => {
      setUrl("");
      return client.invalidateQueries({ queryKey: ["downloads"] });
    },
  });

  return <div className="page downloads-page">
    <header className="page-header">
      <h1>下载管理</h1>
      <button className="button secondary" aria-haspopup="dialog" aria-expanded={showHistory} onClick={() => setShowHistory(true)}>
        <History size={16} />下载记录
        {queued.length > 0 && <span className="download-count" aria-label={queued.length + " 个未完成任务"}>{queued.length}</span>}
      </button>
    </header>
    <section className="panel">
      <div className="segments download-modes">
        <button aria-pressed={!direct} onClick={() => setDirect(false)}>搜索歌曲</button>
        <button aria-pressed={direct} onClick={() => setDirect(true)}>音频直链</button>
      </div>
      {!direct ? <MusicSearch queuedSongs={queuedSongs} /> : <>
        <form className="inline-form" noValidate onSubmit={e => {
          e.preventDefault();
          if (!validLink(url.trim())) { setInvalid(true); return; }
          if (!isPreview) add.mutate(url.trim());
        }}>
          <input aria-label="音频直链" type="url" spellCheck={false} value={url} disabled={add.isPending}
            placeholder="https://example.com/music.flac" aria-invalid={invalid} aria-describedby="url-hint"
            onChange={e => { setUrl(e.target.value); setInvalid(false); add.reset(); }}
            onBlur={() => setInvalid(!!url.trim() && !validLink(url.trim()))} />
          <button className="button primary" disabled={isPreview || add.isPending || !url.trim()}><Download size={16} />加入队列</button>
        </form>
        <div id="url-hint">
          {add.error && <p role="alert" className="error">{String(add.error)}</p>}
          {invalid && <p role="alert" className="error">请输入完整的音频直链，路径应以 .flac、.mp3 等音频扩展名结尾。</p>}
          {isPreview && <p className="preview-help">浏览器预览可检查链接格式。请在桌面版中下载文件。</p>}
        </div>
      </>}
      {showHistory && <Modal className="download-history" title="下载记录" close={() => setShowHistory(false)}>
        {directory && <small className="download-path" title={directory}>保存到 {directory}</small>}
        <QueryState query={downloads}>
          <DownloadList jobs={[...queued, ...jobs.filter(job => !isQueued(job))]} />
        </QueryState>
      </Modal>}
    </section>
  </div>;
}

function isQueued(job: DownloadJob) {
  return ["pending", "downloading", "paused"].includes(job.status);
}

function DownloadList({ jobs }: { jobs: DownloadJob[] }) {
  const client = useQueryClient();
  const task = useMutation({
    mutationFn: ({ id, action }: { id: string; action: "pause" | "resume" | "cancel" }) => nativeDownload[action](id),
    onSuccess: () => client.invalidateQueries({ queryKey: ["downloads"] }),
  });
  if (!jobs.length) return <div className="empty-state"><History size={28} />暂无下载记录</div>;

  return <>
    {task.error && <p role="alert" className="error">{String(task.error)}</p>}
    <ul className="download-list">
      {jobs.map(job => {
        const active = job.status === "downloading" || job.status === "pending";
        const retry = ["failed", "canceled"].includes(job.status) && (job.kind === "music" || validLink(job.url));
        const name = job.name || job.url.split("?")[0]?.split("/").pop() || "音频文件";
        return <li key={job.id}>
          <div className="download-info">
            <strong title={name}>{name}</strong>
            <small>
              {job.kind === "music" && job.status === "pending" ? "正在获取下载地址…" : statusLabel(job.status)}
              {job.quality && " · " + job.quality}
              {isQueued(job) && job.totalBytes > 0 && " · " + job.progress.toFixed(0) + "% · " + formatBytes(job.doneBytes) + " / " + formatBytes(job.totalBytes)}
              {job.status === "done" && job.totalBytes > 0 && " · " + formatBytes(job.totalBytes)}
            </small>
            {active && <progress value={job.totalBytes > 0 ? job.progress : undefined} max={100} aria-label="下载进度" />}
            {job.error && <p className="error">{job.error}</p>}
          </div>
          {!isPreview && (isQueued(job) || retry) && <div className="download-actions">
            <button className="button secondary" disabled={task.isPending}
              onClick={() => task.mutate({ id: job.id, action: active ? "pause" : "resume" })}>{active ? "暂停" : retry ? "重试" : "继续"}</button>
            {active && <button className="button secondary" disabled={task.isPending}
              onClick={() => task.mutate({ id: job.id, action: "cancel" })}>取消</button>}
          </div>}
        </li>;
      })}
    </ul>
  </>;
}
