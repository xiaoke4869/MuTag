/** Turn native missing-file errors into a short, user-facing message. */
export function playbackErrorMessage(error: unknown): string {
  const message = String(error);
  const missing = message.match(/open\s+(.+?):\s+no such file or directory/i);
  if (!missing) return message;

  const path = (missing[1] ?? "").replace(/^['"]|['"]$/g, "");
  const name = path.split(/[\\/]/).filter(Boolean).at(-1) || path;
  return `文件不存在：${name}`;
}
