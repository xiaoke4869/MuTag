//! Native tag engine for MuTag.
//!
//! This crate exposes a deliberately small C ABI over `lofty`. Every call
//! returns an owned UTF-8 JSON string with one of these envelopes:
//!
//! ```json
//! {"ok":true,"data":{...}}
//! {"ok":false,"error":{"code":"read","message":"..."}}
//! ```
//!
//! The caller must release the string with `mygo_tags_free`. Tag writes mutate
//! the file's primary tag in place, so frames and fields this crate does not
//! understand are preserved by `lofty`.

mod lyrics;
use lofty::id3::v2::Id3v2Tag;
use lyrics::has_timing;
use std::collections::HashMap;
use std::ffi::{c_char, CStr, CString};
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::path::Path;

use base64::engine::general_purpose::STANDARD as BASE64;
use base64::Engine as _;
use lofty::config::WriteOptions;
use lofty::file::{AudioFile, FileType, TaggedFile, TaggedFileExt};
use lofty::picture::{MimeType, Picture, PictureType};
use lofty::prelude::*;
use lofty::probe::Probe;
use lofty::tag::{ItemKey, ItemValue, Tag, TagItem, TagType};
use serde::{Deserialize, Serialize};

const ABI_VERSION: u32 = 1;

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct TagSet {
    #[serde(default)]
    duration: f64,
    #[serde(default)]
    title: String,
    #[serde(default)]
    artist: String,
    #[serde(default)]
    album_artist: String,
    #[serde(default)]
    album: String,
    #[serde(default)]
    track_no: u32,
    #[serde(default)]
    disc_no: u32,
    #[serde(default)]
    year: u32,
    #[serde(default)]
    genre: String,
    #[serde(default)]
    comment: String,
    #[serde(default)]
    lyrics: String,
    #[serde(default)]
    has_cover: bool,
    #[serde(default)]
    path: String,
    #[serde(default)]
    format: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct CoverSnapshot {
    data: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
struct TagSnapshot {
    tag: TagSet,
    cover: Option<CoverSnapshot>,
    synced: String,
    uslt: Option<Vec<LyricSnapshot>>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct LyricSnapshot {
    language: [u8; 3],
    description: String,
    text: String,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
struct TagPatch {
    fields: HashMap<String, String>,
    cover_file: String,
    rewrite_cover: bool,
    lyrics: String,
    overwrite: bool,
    write_sidecar: bool,
    id3_version: String,
}

#[derive(Debug)]
struct NativeError {
    code: &'static str,
    message: String,
}

impl NativeError {
    fn new(code: &'static str, message: impl Into<String>) -> Self {
        Self {
            code,
            message: message.into(),
        }
    }
}

fn success<T: Serialize>(data: T) -> String {
    serde_json::json!({"ok": true, "data": data}).to_string()
}

fn failure(code: &str, message: &str) -> String {
    serde_json::json!({"ok": false, "error": {"code": code, "message": message}}).to_string()
}

fn ffi_call<T, F>(f: F) -> *mut c_char
where
    T: Serialize,
    F: FnOnce() -> Result<T, NativeError>,
{
    let result = catch_unwind(AssertUnwindSafe(f));
    let payload = match result {
        Ok(Ok(data)) => success(data),
        Ok(Err(err)) => failure(err.code, &err.message),
        Err(payload) => failure("panic", &panic_text(payload)),
    };
    into_c_string(payload)
}

fn panic_text(payload: Box<dyn std::any::Any + Send>) -> String {
    if let Some(text) = payload.downcast_ref::<&str>() {
        (*text).to_string()
    } else if let Some(text) = payload.downcast_ref::<String>() {
        text.clone()
    } else {
        "native tag module panicked".to_string()
    }
}

fn into_c_string(value: String) -> *mut c_char {
    CString::new(value)
        .unwrap_or_else(|_| {
            CString::new(
                r#"{"ok":false,"error":{"code":"internal","message":"response contains a NUL byte"}}"#,
            )
            .expect("static JSON is valid")
        })
        .into_raw()
}

fn cstr(ptr: *const c_char) -> Result<String, NativeError> {
    if ptr.is_null() {
        return Err(NativeError::new("invalid_argument", "null string"));
    }
    let value = unsafe { CStr::from_ptr(ptr) };
    value
        .to_str()
        .map(str::to_owned)
        .map_err(|_| NativeError::new("invalid_argument", "string is not UTF-8"))
}

fn open_tagged(path: &Path) -> Result<TaggedFile, NativeError> {
    Probe::open(path)
        .map_err(|err| NativeError::new("read", err.to_string()))?
        .read()
        .map_err(|err| NativeError::new("read", err.to_string()))
}

fn ensure_primary_tag(tagged: &mut TaggedFile) {
    if tagged.primary_tag().is_none() {
        let tag_type = tagged.primary_tag_type();
        tagged.insert_tag(Tag::new(tag_type));
    }
}

fn readable_tag(tagged: &TaggedFile) -> Option<&Tag> {
    tagged.primary_tag().or_else(|| tagged.first_tag())
}

fn front_cover(tag: &Tag) -> Option<&Picture> {
    tag.pictures()
        .iter()
        .find(|picture| picture.pic_type() == PictureType::CoverFront)
        .or_else(|| tag.pictures().first())
}

fn mime_for(data: &[u8]) -> Option<MimeType> {
    if data.starts_with(&[0xFF, 0xD8, 0xFF]) {
        Some(MimeType::Jpeg)
    } else if data.starts_with(&[0x89, b'P', b'N', b'G']) {
        Some(MimeType::Png)
    } else {
        None
    }
}

fn format_name(tagged: &TaggedFile) -> String {
    match tagged.file_type() {
        FileType::Mpeg => "MP3".to_string(),
        other => format!("{other:?}").to_uppercase(),
    }
}

fn tagset_from_tagged(path: &Path, tagged: &TaggedFile) -> TagSet {
    let mut set = TagSet {
        path: path.display().to_string(),
        format: format_name(tagged),
        duration: tagged.properties().duration().as_secs_f64(),
        ..TagSet::default()
    };

    let Some(tag) = readable_tag(tagged) else {
        return set;
    };

    set.title = text(tag, &ItemKey::TrackTitle);
    set.artist = text(tag, &ItemKey::TrackArtist);
    set.album = text(tag, &ItemKey::AlbumTitle);
    set.album_artist = text(tag, &ItemKey::AlbumArtist);
    set.genre = text(tag, &ItemKey::Genre);
    set.comment = text(tag, &ItemKey::Comment);
    set.lyrics = text(tag, &ItemKey::Lyrics);
    set.track_no = tag.track().unwrap_or(0);
    set.disc_no = tag.disk().unwrap_or(0);
    set.year = tag.year().unwrap_or(0);
    set.has_cover = !tag.pictures().is_empty();
    set
}

fn text(tag: &Tag, key: &ItemKey) -> String {
    tag.get_string(key).unwrap_or_default().to_string()
}

fn read_tagset(path: &Path) -> Result<TagSet, NativeError> {
    let tagged = open_tagged(path)?;
    Ok(tagset_from_tagged(path, &tagged))
}

// Keep artwork out of the scanner and regular metadata responses.
fn read_cover(path: &Path) -> Result<String, NativeError> {
    let tagged = open_tagged(path)?;
    let Some(picture) = readable_tag(&tagged).and_then(front_cover) else {
        return Ok(String::new());
    };
    let data = picture.data();
    if data.len() > 12 << 20 {
        return Ok(String::new());
    }
    let mime = match mime_for(data) {
        Some(MimeType::Png) => "image/png",
        Some(MimeType::Jpeg) => "image/jpeg",
        _ => return Ok(String::new()),
    };
    Ok(format!("data:{mime};base64,{}", BASE64.encode(data)))
}

fn set_text(tag: &mut Tag, key: ItemKey, value: &str) {
    if value.trim().is_empty() {
        tag.remove_key(&key);
    } else {
        tag.insert_text(key, value.to_string());
    }
}

fn set_text_if_allowed(tag: &mut Tag, key: ItemKey, value: &str, overwrite: bool) {
    if overwrite {
        set_text(tag, key, value);
        return;
    }
    if value.trim().is_empty() {
        return;
    }
    let current_empty = tag
        .get_string(&key)
        .map(|current| current.trim().is_empty())
        .unwrap_or(true);
    if current_empty {
        tag.insert_text(key, value.to_string());
    }
}

// lofty 0.22 discards TDRC text frames when writing ID3v2.3. A raw TYER
// text frame survives and is upgraded back to TDRC when read.
fn set_year_for(tag: &mut Tag, year: u32, id3_version: &str) {
    if tag.tag_type() == TagType::Id3v2 && id3_version.trim() != "2.4" {
        tag.remove_key(&ItemKey::Year);
        tag.remove_key(&ItemKey::RecordingDate);
        tag.insert_unchecked(TagItem::new(
            ItemKey::Unknown("TYER".to_string()),
            ItemValue::Text(year.to_string()),
        ));
    } else {
        tag.set_year(year);
    }
}

fn apply_patch_to_tag(tag: &mut Tag, patch: &TagPatch) {
    for (key, name) in [
        (ItemKey::TrackTitle, "title"),
        (ItemKey::TrackArtist, "artist"),
        (ItemKey::AlbumTitle, "album"),
        (ItemKey::AlbumArtist, "albumArtist"),
        (ItemKey::Genre, "genre"),
        (ItemKey::Comment, "comment"),
    ] {
        if let Some(value) = patch.fields.get(name) {
            set_text_if_allowed(tag, key, value, patch.overwrite);
        }
    }

    if patch.overwrite {
        if patch.fields.get("trackNo").is_some_and(String::is_empty) {
            tag.remove_track();
        }
        if patch.fields.get("discNo").is_some_and(String::is_empty) {
            tag.remove_disk();
        }
        if patch.fields.get("year").is_some_and(String::is_empty) {
            tag.remove_year();
            tag.remove_key(&ItemKey::RecordingDate);
        }
    }

    if let Some(value) = patch
        .fields
        .get("trackNo")
        .and_then(|raw| raw.trim().parse::<u32>().ok())
        .filter(|value| *value > 0)
    {
        if patch.overwrite || tag.track().unwrap_or(0) == 0 {
            tag.set_track(value);
        }
    }

    if let Some(value) = patch
        .fields
        .get("discNo")
        .and_then(|raw| raw.trim().parse::<u32>().ok())
        .filter(|value| *value > 0)
    {
        if patch.overwrite || tag.disk().unwrap_or(0) == 0 {
            tag.set_disk(value);
        }
    }

    if let Some(value) = patch
        .fields
        .get("year")
        .and_then(|raw| raw.trim().parse::<u32>().ok())
        .filter(|value| *value > 0)
    {
        if patch.overwrite || tag.year().is_none() {
            set_year_for(tag, value, &patch.id3_version);
        }
    }
}

fn apply_tagset(tag: &mut Tag, set: &TagSet) {
    set_text(tag, ItemKey::TrackTitle, &set.title);
    set_text(tag, ItemKey::TrackArtist, &set.artist);
    set_text(tag, ItemKey::AlbumTitle, &set.album);
    set_text(tag, ItemKey::AlbumArtist, &set.album_artist);
    set_text(tag, ItemKey::Genre, &set.genre);
    set_text(tag, ItemKey::Comment, &set.comment);
    set_text(tag, ItemKey::Lyrics, &set.lyrics);

    if set.track_no > 0 {
        tag.set_track(set.track_no);
    } else {
        tag.remove_track();
    }
    if set.disc_no > 0 {
        tag.set_disk(set.disc_no);
    } else {
        tag.remove_disk();
    }
    if set.year > 0 {
        tag.set_year(set.year);
    } else {
        tag.remove_year();
    }
}

fn front_cover_index(tag: &Tag) -> Option<usize> {
    // MP4 covr has no picture types. The first image is the displayed cover.
    if tag.tag_type() == TagType::Mp4Ilst {
        return (!tag.pictures().is_empty()).then_some(0);
    }
    tag.pictures()
        .iter()
        .position(|picture| picture.pic_type() == PictureType::CoverFront)
}

fn apply_cover(tag: &mut Tag, data: &[u8], overwrite: bool) -> bool {
    if !overwrite && front_cover_index(tag).is_some() {
        return false;
    }
    replace_cover(tag, data);
    true
}

fn replace_cover(tag: &mut Tag, data: &[u8]) {
    let index = front_cover_index(tag).unwrap_or(tag.pictures().len());
    let picture = Picture::new_unchecked(
        PictureType::CoverFront,
        mime_for(data),
        // ID3v2.3 uses UTF-16. An explicit empty description makes lofty
        // write its full terminator instead of consuming the first image byte.
        Some(String::new()),
        data.to_vec(),
    );
    tag.set_picture(index, picture);
}

fn remove_cover(tag: &mut Tag) {
    if let Some(index) = front_cover_index(tag) {
        tag.remove_picture(index);
    }
}

fn write_options(patch: &TagPatch) -> WriteOptions {
    WriteOptions::default().use_id3v23(patch.id3_version.trim() != "2.4")
}

// Save MP3 via the typed tag. The generic writer resets USLT languages
// to XXX and does not expose binary SYLT frames for replacement.
fn save_tags(
    mut tagged: TaggedFile,
    path: &Path,
    options: WriteOptions,
    synced: Option<Option<&[u8]>>,
) -> Result<(), NativeError> {
    let result = if tagged.file_type() == FileType::Mpeg {
        let tag = tagged
            .remove(TagType::Id3v2)
            .ok_or_else(|| NativeError::new("write", "缺少 ID3v2 标签"))?;
        let mut id3 = Id3v2Tag::from(tag);
        if let Some(data) = synced {
            lyrics::replace(&mut id3, data);
        }
        id3.save_to_path(path, options)
    } else {
        tagged.save_to_path(path, options)
    };
    result.map_err(|err| NativeError::new("write", err.to_string()))
}

fn set_mp3_lyrics(tag: &mut Tag, value: &str, language: [u8; 3]) {
    if value.trim().is_empty() {
        tag.remove_key(&ItemKey::Lyrics);
    } else {
        let mut item = TagItem::new(ItemKey::Lyrics, ItemValue::Text(value.to_owned()));
        item.set_lang(language);
        tag.insert(item);
    }
}

fn write_patch(path: &Path, patch: &TagPatch) -> Result<TagSet, NativeError> {
    let mut cover_bytes = if patch.cover_file.trim().is_empty() {
        None
    } else {
        Some(
            std::fs::read(patch.cover_file.trim())
                .map_err(|err| NativeError::new("cover", err.to_string()))?,
        )
    };

    let mut tagged = open_tagged(path)?;
    if cover_bytes.is_none() && patch.rewrite_cover {
        cover_bytes = readable_tag(&tagged)
            .and_then(front_cover)
            .map(|picture| picture.data().to_vec());
        if cover_bytes.is_none() {
            return Err(NativeError::new("cover", "没有可重新写入的内嵌封面"));
        }
    }
    ensure_primary_tag(&mut tagged);
    let mp3 = tagged.file_type() == FileType::Mpeg;
    let mut cover_written = false;
    let expected;
    let mut synced = None;
    {
        let tag = tagged
            .primary_tag_mut()
            .ok_or_else(|| NativeError::new("write", "file has no writable primary tag"))?;
        apply_patch_to_tag(tag, patch);
        let requested = if patch.lyrics.trim().is_empty() {
            patch.fields.get("lyrics").map(String::as_str)
        } else {
            Some(patch.lyrics.as_str())
        };
        expected = requested
            .filter(|v| {
                patch.overwrite
                    || (!v.trim().is_empty() && text(tag, &ItemKey::Lyrics).trim().is_empty())
            })
            .map(|v| if v.trim().is_empty() { "" } else { v });
        if let Some(value) = expected {
            if mp3 {
                let lang = tag
                    .get(&ItemKey::Lyrics)
                    .map(|item| *item.lang())
                    .filter(|lang| lang != b"XXX" && lang.iter().all(u8::is_ascii_alphabetic))
                    .unwrap_or(*b"und");
                // Rebuilding SYLT for an existing LRC must preserve other USLT translations.
                if tag.get_items(&ItemKey::Lyrics).count() <= 1
                    || tag.get_string(&ItemKey::Lyrics) != Some(value)
                {
                    set_mp3_lyrics(tag, value, lang);
                }
                synced = Some(lyrics::encode(value, lang)?);
            } else {
                set_text(tag, ItemKey::Lyrics, value);
            }
        }
        if let Some(data) = cover_bytes.as_deref() {
            cover_written = apply_cover(tag, data, patch.overwrite || patch.rewrite_cover);
        }
        // Reading an empty APIC description turns it back into None. On a
        // later ID3v2.3 edit lofty then writes a one-byte UTF-16 terminator.
        if tag.tag_type() == TagType::Id3v2 && patch.id3_version.trim() != "2.4" {
            for i in 0..tag.pictures().len() {
                if tag.pictures()[i].description().is_none() {
                    let mut picture = tag.pictures()[i].clone();
                    picture.set_description(Some(String::new()));
                    tag.set_picture(i, picture);
                }
            }
        }
    }

    save_tags(
        tagged,
        path,
        write_options(patch),
        synced.as_ref().map(|s| s.as_deref()),
    )?;

    let mut saved = open_tagged(path)?;
    if cover_written
        && readable_tag(&saved)
            .and_then(front_cover)
            .map(Picture::data)
            != cover_bytes.as_deref()
    {
        return Err(NativeError::new("cover", "无法在歌曲文件中读回写入的封面"));
    }
    let set = tagset_from_tagged(path, &saved);
    if expected.is_some_and(|value| set.lyrics != value) {
        return Err(NativeError::new("lyrics", "无法在歌曲文件中读回写入的歌词"));
    }
    if let Some(data) = synced {
        let id3 = saved.remove(TagType::Id3v2).map(Id3v2Tag::from);
        if id3.as_ref().and_then(lyrics::current) != data.as_deref() {
            return Err(NativeError::new("lyrics", "同步歌词回读校验失败"));
        }
    }
    if patch.write_sidecar && has_timing(&patch.lyrics) && set.lyrics == patch.lyrics {
        std::fs::write(path.with_extension("lrc"), &patch.lyrics)
            .map_err(|err| NativeError::new("sidecar", err.to_string()))?;
    }
    Ok(set)
}

fn snapshot(path: &Path) -> Result<TagSnapshot, NativeError> {
    let tagged = open_tagged(path)?;
    let tag = readable_tag(&tagged);
    let cover = tag.and_then(front_cover).map(|picture| CoverSnapshot {
        data: BASE64.encode(picture.data()),
    });
    let uslt = if tagged.file_type() == FileType::Mpeg {
        Some(
            tag.into_iter()
                .flat_map(|t| t.get_items(&ItemKey::Lyrics))
                .map(|item| LyricSnapshot {
                    language: *item.lang(),
                    description: item.description().to_owned(),
                    text: item.value().text().unwrap_or_default().to_owned(),
                })
                .collect(),
        )
    } else {
        None
    };
    let synced = if tagged.file_type() == FileType::Mpeg {
        tagged
            .primary_tag()
            .cloned()
            .map(Id3v2Tag::from)
            .and_then(|id3| lyrics::current(&id3).map(|data| BASE64.encode(data)))
            .unwrap_or_default()
    } else {
        String::new()
    };
    Ok(TagSnapshot {
        uslt,
        synced,
        tag: tagset_from_tagged(path, &tagged),
        cover,
    })
}

fn restore(path: &Path, snapshot_json: &str) -> Result<TagSet, NativeError> {
    let snapshot: TagSnapshot = serde_json::from_str(snapshot_json)
        .map_err(|err| NativeError::new("snapshot", err.to_string()))?;
    let cover = snapshot
        .cover
        .as_ref()
        .map(|cover| {
            BASE64
                .decode(&cover.data)
                .map_err(|err| NativeError::new("snapshot", err.to_string()))
        })
        .transpose()?;

    let mut tagged = open_tagged(path)?;
    ensure_primary_tag(&mut tagged);
    let synced = lyrics::decode_snapshot(&snapshot.synced)?;
    {
        let tag = tagged
            .primary_tag_mut()
            .ok_or_else(|| NativeError::new("restore", "file has no writable primary tag"))?;
        apply_tagset(tag, &snapshot.tag);
        if let Some(items) = snapshot.uslt {
            tag.remove_key(&ItemKey::Lyrics);
            for saved in items {
                let mut item = TagItem::new(ItemKey::Lyrics, ItemValue::Text(saved.text));
                item.set_lang(saved.language);
                item.set_description(saved.description);
                tag.push(item);
            }
        }
        match cover.as_deref() {
            Some(data) => replace_cover(tag, data),
            None => remove_cover(tag),
        }
    }

    save_tags(
        tagged,
        path,
        WriteOptions::default(),
        Some(synced.as_deref()),
    )?;

    read_tagset(path)
}

#[no_mangle]
pub extern "C" fn mygo_tags_abi_version() -> u32 {
    ABI_VERSION
}

#[no_mangle]
pub extern "C" fn mygo_tags_read(path: *const c_char) -> *mut c_char {
    ffi_call(|| {
        let path = cstr(path)?;
        read_tagset(Path::new(&path))
    })
}

#[no_mangle]
pub extern "C" fn mygo_tags_cover(path: *const c_char) -> *mut c_char {
    ffi_call(|| read_cover(Path::new(&cstr(path)?)))
}

#[no_mangle]
pub extern "C" fn mygo_tags_write(path: *const c_char, patch_json: *const c_char) -> *mut c_char {
    ffi_call(|| {
        let path = cstr(path)?;
        let patch_json = cstr(patch_json)?;
        let patch: TagPatch = serde_json::from_str(&patch_json)
            .map_err(|err| NativeError::new("patch", err.to_string()))?;
        write_patch(Path::new(&path), &patch)
    })
}

#[no_mangle]
pub extern "C" fn mygo_tags_snapshot(path: *const c_char) -> *mut c_char {
    ffi_call(|| {
        let path = cstr(path)?;
        serde_json::to_string(&snapshot(Path::new(&path))?)
            .map_err(|err| NativeError::new("snapshot", err.to_string()))
    })
}

#[no_mangle]
pub extern "C" fn mygo_tags_restore(
    path: *const c_char,
    snapshot_json: *const c_char,
) -> *mut c_char {
    ffi_call(|| {
        let path = cstr(path)?;
        let snapshot_json = cstr(snapshot_json)?;
        restore(Path::new(&path), &snapshot_json)
    })
}

/// # Safety
///
/// `value` must be a pointer returned by this library and must not be used
/// again after this call.
#[no_mangle]
pub unsafe extern "C" fn mygo_tags_free(value: *mut c_char) {
    if !value.is_null() {
        drop(unsafe { CString::from_raw(value) });
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Write;
    use std::path::PathBuf;
    use std::sync::atomic::{AtomicU64, Ordering};

    static NEXT_ID: AtomicU64 = AtomicU64::new(0);

    fn temp_wav() -> PathBuf {
        let id = NEXT_ID.fetch_add(1, Ordering::Relaxed);
        let path = std::env::temp_dir().join(format!(
            "mygo-tags-test-{}-{}-{}.wav",
            std::process::id(),
            id,
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        ));
        write_silent_wav(&path);
        path
    }

    fn write_silent_wav(path: &Path) {
        const SAMPLE_RATE: u32 = 8000;
        const CHANNELS: u16 = 1;
        const BITS: u16 = 16;
        const SECONDS: u32 = 1;
        let data_len = SAMPLE_RATE * CHANNELS as u32 * (BITS / 8) as u32 * SECONDS;
        let byte_rate = SAMPLE_RATE * CHANNELS as u32 * (BITS / 8) as u32;
        let block_align = CHANNELS * BITS / 8;

        let mut file = std::fs::File::create(path).unwrap();
        file.write_all(b"RIFF").unwrap();
        file.write_all(&(36 + data_len).to_le_bytes()).unwrap();
        file.write_all(b"WAVEfmt ").unwrap();
        file.write_all(&16u32.to_le_bytes()).unwrap();
        file.write_all(&1u16.to_le_bytes()).unwrap();
        file.write_all(&CHANNELS.to_le_bytes()).unwrap();
        file.write_all(&SAMPLE_RATE.to_le_bytes()).unwrap();
        file.write_all(&byte_rate.to_le_bytes()).unwrap();
        file.write_all(&block_align.to_le_bytes()).unwrap();
        file.write_all(&BITS.to_le_bytes()).unwrap();
        file.write_all(b"data").unwrap();
        file.write_all(&data_len.to_le_bytes()).unwrap();
        file.write_all(&vec![0u8; data_len as usize]).unwrap();
    }

    #[test]
    fn writes_and_reads_tags() {
        let path = temp_wav();
        let mut fields = HashMap::new();
        fields.insert("title".to_string(), "Test Title".to_string());
        fields.insert("artist".to_string(), "Test Artist".to_string());
        fields.insert("album".to_string(), "Test Album".to_string());
        fields.insert("albumArtist".to_string(), "Album Artist".to_string());
        fields.insert("trackNo".to_string(), "3".to_string());
        fields.insert("discNo".to_string(), "2".to_string());
        fields.insert("year".to_string(), "2026".to_string());

        let patch = TagPatch {
            fields,
            lyrics: "first line\nsecond line".to_string(),
            overwrite: true,
            id3_version: "2.3".to_string(),
            ..TagPatch::default()
        };

        let written = write_patch(&path, &patch).unwrap();
        assert_eq!(written.title, "Test Title");
        assert_eq!(written.artist, "Test Artist");
        assert_eq!(written.album_artist, "Album Artist");
        assert_eq!(written.track_no, 3);
        assert_eq!(written.disc_no, 2);
        assert_eq!(written.year, 2026);
        assert!(written.lyrics.contains("second line"));

        let read = read_tagset(&path).unwrap();
        assert_eq!(read.title, "Test Title");
        assert_eq!(read.album, "Test Album");
        assert_eq!(read.format, "WAV");

        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn snapshot_round_trips() {
        let path = temp_wav();
        let mut first = HashMap::new();
        first.insert("title".to_string(), "Before".to_string());
        write_patch(
            &path,
            &TagPatch {
                fields: first,
                overwrite: true,
                ..TagPatch::default()
            },
        )
        .unwrap();

        let snap = serde_json::to_string(&snapshot(&path).unwrap()).unwrap();

        let mut second = HashMap::new();
        second.insert("title".to_string(), "After".to_string());
        write_patch(
            &path,
            &TagPatch {
                fields: second,
                overwrite: true,
                ..TagPatch::default()
            },
        )
        .unwrap();
        assert_eq!(read_tagset(&path).unwrap().title, "After");

        let restored = restore(&path, &snap).unwrap();
        assert_eq!(restored.title, "Before");
        assert_eq!(read_tagset(&path).unwrap().title, "Before");

        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn embeds_cover_even_when_lyrics_sidecar_enabled() {
        let path = temp_wav();
        let cover_path = path.with_extension("cover-src.png");
        std::fs::write(
            &cover_path,
            [0x89, b'P', b'N', b'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0],
        )
        .unwrap();

        let mut fields = HashMap::new();
        fields.insert("title".to_string(), "With Cover".to_string());
        let written = write_patch(
            &path,
            &TagPatch {
                fields,
                cover_file: cover_path.display().to_string(),
                overwrite: true,
                write_sidecar: true,
                id3_version: "2.4".to_string(),
                ..TagPatch::default()
            },
        )
        .unwrap();
        assert!(written.has_cover);
        assert_eq!(
            read_cover(&path).unwrap(),
            format!(
                "data:image/png;base64,{}",
                BASE64.encode(std::fs::read(&cover_path).unwrap())
            )
        );

        assert!(!path.with_extension("cover.png").exists());
        assert!(!path.with_extension("cover.jpg").exists());

        let snap = snapshot(&path).unwrap();
        assert!(snap.cover.is_some());
        let cover = read_cover(&path).unwrap();
        write_patch(
            &path,
            &TagPatch {
                fields: HashMap::from([("title".to_owned(), "Edited".to_owned())]),
                id3_version: "2.3".to_owned(),
                overwrite: true,
                ..TagPatch::default()
            },
        )
        .unwrap();
        assert_eq!(read_cover(&path).unwrap(), cover);

        let _ = std::fs::remove_file(&cover_path);
        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn rejects_fake_timecodes() {
        assert!(!has_timing("one\ntwo"));
        assert!(!has_timing("[00:00.00]one\n[00:00]two"));
        assert!(has_timing("[00:00][00:12.00]one"));
    }
}
