import type { TagCandidate, TagPatch, TagSet } from "../mygo";
import type { TagKey } from "./track-utils";

export type Values = Record<TagKey, string>;
export type Targets = { embed: boolean; external: boolean };

export function applyCandidate(before: Values, candidate: TagCandidate | undefined, overwrite: boolean, manual: Partial<Values>) {
  const values = { ...before };
  for (const { key, proposed } of candidate?.fields ?? []) {
    const field = key as TagKey;
    if (Object.hasOwn(before, key) && proposed && (overwrite || !before[field])) values[field] = proposed;
  }
  return { ...values, ...manual };
}

export function tagPatch(trackId: string, before: Values, values: Values, coverUrl: string): TagPatch {
  const fields: Record<string, string> = {};
  for (const key of Object.keys(before) as TagKey[]) {
    const value = values[key].trim();
    if (value !== before[key]) fields[key] = value;
  }
  return { trackId, fields, overwrite: true, coverUrl, rewriteCover: false, lyrics: "", writeSidecar: false, sidecarOnly: false, replaceSidecar: false };
}

export function lyricPatch(trackId: string, original: TagSet, lyrics: string, { embed, external }: Targets, rewrite = false): TagPatch {
  const writeSidecar = external && !!lyrics && lyrics !== original.sidecar;
  const embedded = embed && !!lyrics && (lyrics !== original.embedded || rewrite);
  return { trackId, fields: {}, coverUrl: "", rewriteCover: false, overwrite: true, lyrics: embedded || writeSidecar ? lyrics : "",
    writeSidecar, sidecarOnly: writeSidecar && !embedded, replaceSidecar: writeSidecar && original.hasSidecar };
}
