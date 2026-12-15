use super::{NativeError, BASE64};
use base64::Engine as _;
use lofty::id3::v2::{
    BinaryFrame, Frame, FrameId, Id3v2Tag, SyncTextContentType, SynchronizedTextFrame,
    TimestampFormat,
};
use lofty::TextEncoding;

fn timestamp(s: &str) -> Option<u32> {
    let (minutes, rest) = s.split_once(':')?;
    let (seconds, fraction) = match rest.split_once(['.', ':']) {
        Some((s, f)) if (1..=3).contains(&f.len()) => (s, f),
        Some(_) => return None,
        None => (rest, ""),
    };
    if seconds.len() != 2
        || ![minutes, seconds, fraction]
            .iter()
            .all(|v| v.bytes().all(|b| b.is_ascii_digit()))
    {
        return None;
    }
    let s = seconds.parse::<u32>().ok()?;
    if s >= 60 {
        return None;
    }
    let ms = fraction.parse::<u32>().unwrap_or(0) * 10u32.pow(3 - fraction.len() as u32);
    minutes
        .parse::<u32>()
        .ok()?
        .checked_mul(60000)?
        .checked_add(s * 1000 + ms)
}

fn line(s: &str) -> (Vec<u32>, &str) {
    let mut rest = s.trim_start_matches('\u{feff}').trim();
    let mut times = Vec::new();
    while let Some((stamp, tail)) = rest.strip_prefix('[').and_then(|v| v.split_once(']')) {
        let Some(time) = timestamp(stamp) else { break };
        times.push(time);
        rest = tail.trim_start();
    }
    (times, rest)
}

pub(super) fn has_timing(text: &str) -> bool {
    text.lines().any(|s| line(s).0.iter().any(|&t| t > 0))
}

pub(super) fn encode(text: &str, language: [u8; 3]) -> Result<Option<Vec<u8>>, NativeError> {
    let offset = text
        .lines()
        .find_map(|s| {
            let (key, value) = s
                .trim_start_matches('\u{feff}')
                .trim()
                .strip_prefix('[')?
                .strip_suffix(']')?
                .split_once(':')?;
            if !key.eq_ignore_ascii_case("offset") {
                return None;
            }
            value.trim().parse::<i32>().ok()
        })
        .unwrap_or(0);
    let mut content = Vec::new();
    let mut timed = false;
    // A long chorus may be repeated by many timestamps on one line.
    let mut remaining = 8usize << 20;
    for raw in text.lines() {
        let (times, words) = line(raw);
        if words.is_empty() {
            continue;
        }
        for time in times {
            remaining = remaining
                .checked_sub(words.len() + 8)
                .ok_or_else(|| NativeError::new("lyrics", "展开时间戳后的同步歌词过大"))?;
            timed |= time > 0;
            content.push((
                time.saturating_add_signed(offset.saturating_neg()),
                words.to_owned(),
            ));
        }
    }
    if !timed {
        return Ok(None);
    }
    content.sort_by_key(|cue| cue.0);
    // UTF-16 works in both ID3 versions, including after a later v2.3 edit.
    SynchronizedTextFrame::new(
        TextEncoding::UTF16,
        language,
        TimestampFormat::MS,
        SyncTextContentType::Lyrics,
        Some("MuTag".into()),
        content,
    )
    .as_bytes()
    .map(Some)
    .map_err(|e| NativeError::new("lyrics", e.to_string()))
}

// Only replace our own frame. Keep translations, other apps' karaoke tracks
// and non-lyric SYLT frames intact, even when replacing lyrics with plain text.
fn managed<'a>(frame: &'a Frame<'_>) -> Option<&'a [u8]> {
    let Frame::Binary(binary) = frame else {
        return None;
    };
    if frame.id_str() != "SYLT"
        || binary.data.first() != Some(&(TextEncoding::UTF16 as u8))
        || binary.data.get(4..6) != Some(&[2, 1])
    {
        return None;
    }
    let desc = binary.data.get(6..)?;
    if desc.starts_with(b"\xff\xfeM\0u\0T\0a\0g\0\0\0")
        || desc.starts_with(b"\xfe\xff\0M\0u\0T\0a\0g\0\0")
    {
        return Some(&binary.data);
    }
    None
}

pub(super) fn current(id3: &Id3v2Tag) -> Option<&[u8]> {
    id3.into_iter().find_map(managed)
}

pub(super) fn replace(id3: &mut Id3v2Tag, data: Option<&[u8]>) {
    id3.retain(|frame| managed(frame).is_none());
    if let Some(data) = data {
        id3.insert(Frame::Binary(BinaryFrame::new(
            FrameId::Valid("SYLT".into()),
            data.to_vec(),
        )));
    }
}

pub(super) fn decode_snapshot(data: &str) -> Result<Option<Vec<u8>>, NativeError> {
    if data.is_empty() {
        return Ok(None);
    }
    BASE64
        .decode(data)
        .map(Some)
        .map_err(|e| NativeError::new("snapshot", e.to_string()))
}

#[cfg(test)]
mod tests {
    use super::*;
    use lofty::id3::v2::FrameFlags;

    #[test]
    fn synced_lyrics() {
        let bytes = encode(
            "\u{feff}[offset:+50]\n[00:02.03][00:00.0]中文\n[00:01:123]Verse\n[00:60]bad",
            *b"und",
        )
        .unwrap()
        .unwrap();
        let parsed = SynchronizedTextFrame::parse(&bytes, FrameFlags::default()).unwrap();
        assert_eq!(parsed.timestamp_format, TimestampFormat::MS);
        assert_eq!(parsed.content_type, SyncTextContentType::Lyrics);
        assert_eq!(
            parsed.content,
            [
                (0, "中文".into()),
                (1073, "Verse".into()),
                (1980, "中文".into())
            ]
        );
        assert!(encode("[00:00]plain\n[00:05]", *b"und").unwrap().is_none());
        assert!(encode("[00:00]plain\n[00:00.00]text", *b"und")
            .unwrap()
            .is_none());
    }
}
