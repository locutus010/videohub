package playback

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlanSegmentsFixed(t *testing.T) {
	got := PlanSegments(20, nil, 6)
	if want := []float64{0, 6, 12}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := PlanSegments(24, nil, 6); !reflect.DeepEqual(got, []float64{0, 6, 12, 18}) {
		t.Fatalf("got %v", got)
	}
	if got := PlanSegments(2, nil, 6); !reflect.DeepEqual(got, []float64{0}) {
		t.Fatalf("kurzes Video: got %v", got)
	}
}

func TestPlanSegmentsKeyframes(t *testing.T) {
	got := PlanSegments(16, []float64{0, 2.5, 5, 7.5, 10, 12.5, 15}, 6)
	if want := []float64{0, 7.5}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = PlanSegments(24, []float64{0, 4, 8, 12, 16, 20}, 6)
	if want := []float64{0, 8, 16}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlaylist(t *testing.T) {
	p := Playlist([]float64{0, 6, 12}, 20, func(i int) string { return "seg/" + string(rune('0'+i)) + ".ts" })
	for _, want := range []string{"#EXTM3U\n", "#EXT-X-VERSION:3\n", "#EXT-X-PLAYLIST-TYPE:VOD\n",
		"#EXT-X-TARGETDURATION:8\n", "#EXTINF:6.000,\nseg/0.ts\n", "#EXTINF:6.000,\nseg/1.ts\n",
		"#EXTINF:8.000,\nseg/2.ts\n"} {
		if !strings.Contains(p, want) {
			t.Errorf("fehlt %q in:\n%s", want, p)
		}
	}
	if !strings.HasSuffix(p, "#EXT-X-ENDLIST\n") {
		t.Errorf("kein ENDLIST am Ende:\n%s", p)
	}
}
