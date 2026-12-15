# Rust tag module

`native/tags` contains the real tag engine: a Rust `cdylib` built with
[`lofty`](https://github.com/Serial-ATA/lofty-rs), plus a Go package that binds
its C functions through MyGo's `ffi`.

```
native/tags/
├── tags.go             Go binding (ffi.New / Bind / GoString)
├── mygo-plugin.json    cargo build recipe used by `mygo dev` and `mygo build`
└── rust/
    ├── Cargo.toml
    └── src/lib.rs      tag IO, cover, lyrics, sidecar, snapshot/restore
```

`internal/tags/rust.go` adapts the binding to the `Tagger` interface.
`TagsService.EnableNative` switches to it at startup; if the library is missing
or has the wrong ABI, the app logs a warning and keeps the index-only fallback.

## C ABI

All functions except `mygo_tags_abi_version` and `mygo_tags_free` return an
owned JSON string:

```json
{"ok":true,"data":{...}}
{"ok":false,"error":{"code":"read","message":"..."}}
```

| Function | Purpose |
| --- | --- |
| `mygo_tags_read(path)` | Read the primary tag into `TagSet`. |
| `mygo_tags_cover(path)` | Return the embedded front cover as a JPEG/PNG data URL on demand. |
| `mygo_tags_write(path, patchJson)` | Apply fields, cover and lyrics, then return the new `TagSet`. |
| `mygo_tags_snapshot(path)` | Return a JSON snapshot string (known fields + front cover, base64). |
| `mygo_tags_restore(path, snapshotJson)` | Restore a snapshot and return the new `TagSet`. |
| `mygo_tags_free(ptr)` | Release a returned string. |

`path` is a UTF-8 filesystem path for now. Android SAF will pass a document fd;
that adapter must live in the Kotlin module and call a future fd-based C entry
point, not relabel an fd as a path.

`TagSet` and `Patch` are defined in `tags.go` and mirror
`internal/domain.TagSet` / `TagPatch`. The Go adapter downloads `CoverURL` to a
temporary file and passes it as `coverFile`; Rust never fetches the network.

## Write behavior

- Mutates the file's **primary** tag type, inserting one if the file has none.
- With `overwrite=false`, only empty fields are filled.
- Existing front cover is preserved unless `overwrite=true` or no front cover
  exists.
- Cover art is embedded directly in the audio file. With `writeSidecar=true`,
  only timed lyrics are saved alongside the audio as `<stem>.lrc`.
- MP3 stores the original lyric text in USLT. Timed text also produces a
  millisecond SYLT frame with the descriptor `MuTag`. Plain text removes
  that frame while preserving SYLT frames from other tools. The writer
  checks the saved text and the generated SYLT payload after reopening.
- `id3Version="2.4"` selects ID3v2.4. The default is ID3v2.3.
- Unknown frames are preserved because the existing tag is modified in place.
- Snapshot/restore is a logical snapshot of known fields and the front cover.
  It is kept in memory by `TagsService` for undo; persistent batch undo still
  needs a snapshot store.

## Build and test

From `native/tags`:

```bash
cargo test --manifest-path rust/Cargo.toml
go generate ./...          # go tool mygo native build -target host .
```

From the repository root, `mygo dev` and `mygo build` build the crate
automatically. For Go tests without the MyGo CLI:

```bash
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
mygo native build -target host ./native/tags
go test ./...
```

The library is searched in `.mygo/native/<goos>-<goarch>` and in the app's
resources. `MYGO_NATIVE_MYGO_TAGS` can point at a prebuilt library.

## Android

Android cannot load a desktop `cdylib` directly through this manifest. The
planned Kotlin module opens a SAF document, passes the fd to Rust over JNI, and
implements the same `Tagger` contract. Desktop and Android must share the JSON
schema above so `internal/tags` does not branch by platform.
