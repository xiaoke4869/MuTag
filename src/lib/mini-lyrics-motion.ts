// Mini-player motion is deliberately independent of the player and menu bar.
export const miniLyricEffects = [
  { id: "focus-original", name: "柔焦浮现" },
  { id: "focus-stream", name: "逐字化雾" },
  { id: "focus-bloom", name: "中心凝字" },
] as const;

export type MiniLyricEffect = typeof miniLyricEffects[number]["id"];

export function miniLyricEffect(value: unknown): MiniLyricEffect {
  return miniLyricEffects.find(effect => effect.id === value)?.id ?? "focus-original";
}

const segmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" });
export function lyricCharacters(text: string) {
  return Array.from(segmenter.segment(text), part => part.segment);
}

export function miniCharacterMotion(effect: MiniLyricEffect, index: number, count: number) {
  const center = (count - 1) / 2;
  const delay = effect === "focus-original" ? ((index * 7) % 11) * 28
    : effect === "focus-stream" ? index / Math.max(1, count - 1) * 500
      : Math.abs(index - center) / Math.max(1, center) * 430;
  const duration = effect === "focus-original" ? 850 : effect === "focus-stream" ? 620 : 650;
  // Sample the same smooth focus curves as the approved HTML studies.
  const keyframes: Keyframe[] = Array.from({ length: 37 }, (_, step) => {
    const p = step / 36;
    const smooth = p * p * (3 - 2 * p);
    const settle = 1 - (1 - p) ** 3;
    const blur = effect === "focus-original" ? .32 * (1 - smooth)
      : (effect === "focus-stream" ? .23 : .29) * (1 - settle);
    const transform = effect === "focus-original"
      ? `translateX(${(index - center) * .24 * (1 - smooth)}em) scale(${1.32 - .32 * smooth})`
      : effect === "focus-bloom" ? `scale(${1.12 - .12 * settle})` : "none";
    return { offset: p, opacity: smooth, filter: `blur(${blur}em)`, transform };
  });
  return { keyframes, delay, duration };
}
