// Package lyrics implements the playback timing rules in src/lib/playback-lyrics.ts.
package lyrics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Cue struct {
	Time float64 // seconds, after applying the global offset
	Text string
}

var (
	offsetTag = regexp.MustCompile(`(?i)\[offset:\s*([+-]?\d+)\s*\]`)
	timeTag   = regexp.MustCompile(`^\[(\d+):([0-5]\d)(?:[.:](\d{1,3}))?\]\s*`)
	wordTag   = regexp.MustCompile(`<\d+:[0-5]\d(?:[.:]\d{1,3})?>`)
	metadata  = regexp.MustCompile(`(?i)^\[[a-z]+:.*\]$`)
)

// Playback prefers timed lyrics unless a write explicitly chose one copy.
func Playback(embedded, sidecar, source string) []Cue {
	if source == "sidecar" && sidecar != "" {
		cues, _ := parse(sidecar)
		return cues
	}
	cues, text := parse(embedded)
	if len(cues) == 0 && sidecar != "" && !(source == "embedded" && text) {
		cues, _ = parse(sidecar)
	}
	return cues
}

func parse(raw string) ([]Cue, bool) {
	var offset int64
	if m := offsetTag.FindStringSubmatch(raw); m != nil {
		if ms, err := strconv.ParseInt(m[1], 10, 32); err == nil {
			offset = ms
		}
	}
	var cues []Cue
	var text, timed bool
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r", "\n"), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || metadata.MatchString(line) {
			continue
		}
		start := len(cues)
		positive := false
		for {
			m := timeTag.FindStringSubmatch(line)
			if m == nil {
				break
			}
			line = line[len(m[0]):]
			minutes, err := strconv.ParseInt(m[1], 10, 32)
			if err != nil {
				continue
			}
			seconds, _ := strconv.ParseInt(m[2], 10, 64)
			fraction, _ := strconv.ParseInt((m[3] + "000")[:3], 10, 64)
			ms := minutes*60000 + seconds*1000 + fraction
			positive = positive || ms > 0
			cues = append(cues, Cue{Time: float64(ms-offset) / 1000})
		}
		line = strings.TrimSpace(wordTag.ReplaceAllString(line, ""))
		if line == "" {
			cues = cues[:start]
			continue
		}
		text = true
		timed = timed || positive
		for i := start; i < len(cues); i++ {
			cues[i].Text = line
		}
	}
	if !timed {
		return nil, text
	}
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].Time < cues[j].Time })
	out := cues[:0]
	for i := 0; i < len(cues); {
		j := i + 1
		for j < len(cues) && cues[j].Time == cues[i].Time {
			j++
		}
		cue := cues[i]
		if j > i+1 {
			lines := []string{cue.Text}
			for _, other := range cues[i+1 : j] {
				if other.Text != lines[len(lines)-1] {
					lines = append(lines, other.Text)
				}
			}
			cue.Text = strings.Join(lines, "\n")
		}
		out = append(out, cue)
		i = j
	}
	return out, text
}

func Current(cues []Cue, seconds float64) int {
	return sort.Search(len(cues), func(i int) bool { return cues[i].Time > seconds }) - 1
}
