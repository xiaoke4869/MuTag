import { useEffect, useState } from "react";

// Average small tiles once. A distant second color keeps warm and cool regions
// distinct even when most of the artwork is a single dark hue.
function sampleColors(image: HTMLImageElement) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 6;
  const ctx = canvas.getContext("2d")!;
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(image, 0, 0, 6, 6);
  const data = ctx.getImageData(0, 0, 6, 6).data;
  const colors = [];
  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 3]! < 128) continue;
    const r = data[i]!, g = data[i + 1]!, b = data[i + 2]!;
    const light = (r + g + b) / 3;
    const chroma = Math.max(r, g, b) - Math.min(r, g, b);
    colors.push({ r, g, b, light, chroma, css: "rgb(" + [r, g, b].join(",") + ")" });
  }
  if (!colors.length) return;
  const accent = colors.sort((a, b) => b.chroma - a.chroma)[0]!;
  const distance = (c: typeof accent) => Math.hypot(c.r - accent.r, c.g - accent.g, c.b - accent.b) + c.chroma;
  const secondary = colors.sort((a, b) => distance(b) - distance(a))[0]!;
  colors.sort((a, b) => a.light - b.light);
  return [accent.css, secondary.css, colors[Math.floor(colors.length * .72)]!.css, colors[0]!.css];
}

export function PlayerBackdrop({ url }: { url: string }) {
  const [palette, setPalette] = useState<string[]>();
  useEffect(() => {
    if (!url) { setPalette(undefined); return; }
    const image = new Image();
    image.onload = () => {
      try { setPalette(sampleColors(image)); }
      catch { setPalette(undefined); } // A remote image may disallow canvas access.
    };
    image.onerror = () => setPalette(undefined);
    image.src = url;
    return () => { image.onload = image.onerror = null; };
  }, [url]);
  return <div className="player-backdrop" aria-hidden="true" style={{ backgroundColor: palette?.[3] }}>
    {[0, 1, 2].map(i => <i key={i} style={{ backgroundColor: palette?.[i] }} />)}
  </div>;
}
