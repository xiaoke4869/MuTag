package lyrics

import (
	"slices"
	"testing"
)

func TestPlayback(t *testing.T) {
	cues := Playback("\ufeff[ti:Test]\r\n[00:10.2][00:02:20]Wind\r\n[00:02.200]<00:02.2>风\n[00:07]\n[offset:+200]", "", "")
	if !slices.Equal(cues, []Cue{{2, "Wind\n风"}, {10, "Wind"}}) {
		t.Fatal(cues)
	}
	for pos, want := range map[float64]int{1.99: -1, 2: 0, 9.999: 0, 10: 1, 100: 1} {
		if got := Current(cues, pos); got != want {
			t.Fatalf("at %v: %v", pos, got)
		}
	}
	const side = "[offset:-50]\n[01:02.003]A"
	for _, tc := range []struct {
		embedded, source string
		want             []Cue
	}{
		{"[00:00]a\n[00:00]b", "", []Cue{{62.053, "A"}}},
		{"plain", "embedded", nil},
		{"[00:05]old", "sidecar", []Cue{{62.053, "A"}}},
		{"[00:05]old", "", []Cue{{5, "old"}}},
		{"[00:00]first\n[00:01]last\n[offset:100]", "", []Cue{{-0.1, "first"}, {0.9, "last"}}},
	} {
		if got := Playback(tc.embedded, side, tc.source); !slices.Equal(got, tc.want) {
			t.Fatalf("%+v got %v", tc, got)
		}
	}
}
