import { isMyGo } from "mygo-runtime";
import * as native from "../mygo";
import * as preview from "./preview";

// Keep browser preview separate from the generated IPC client. A native failure
// must remain visible and must never silently switch to demonstration data.
export const isPreview = !isMyGo();
export const LibraryService = isPreview ? preview.LibraryService : native.LibraryService;
export const PlayerService = isPreview ? preview.PlayerService : native.PlayerService;
export const TagsService = isPreview ? preview.TagsService : native.TagsService;
export const ScanService = isPreview ? preview.ScanService : native.ScanService;
export const DownloadService = isPreview ? preview.DownloadService : native.DownloadService;
export const SettingsService = isPreview ? preview.SettingsService : native.SettingsService;
export const SystemService = isPreview ? preview.SystemService : native.SystemService;
export const events = isPreview ? preview.events : native.events;
export type * from "../mygo";
