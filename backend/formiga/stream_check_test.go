package formiga

import (
	"net/url"
	"testing"
)

func TestFirstSegmentUrlMaster(t *testing.T) {
	base, _ := url.Parse("https://cdn.example/live/master.m3u8")
	body := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000\n1000/index.m3u8\n"

	got := firstSegmentUrl(base, []byte(body))
	if got == nil || got.String() != "https://cdn.example/live/1000/index.m3u8" {
		t.Fatalf("expected the first variant resolved against the base, got %v", got)
	}
}

func TestFirstSegmentUrlMedia(t *testing.T) {
	base, _ := url.Parse("https://cdn.example/live/index.m3u8")
	body := "#EXTM3U\n#EXTINF:5.0,\nseg001.ts\n#EXTINF:5.0,\nseg002.ts\n"

	got := firstSegmentUrl(base, []byte(body))
	if got == nil || got.String() != "https://cdn.example/live/seg001.ts" {
		t.Fatalf("expected the first media segment, got %v", got)
	}
}

func TestFirstSegmentUrlAbsolute(t *testing.T) {
	base, _ := url.Parse("https://cdn.example/live/index.m3u8")
	body := "#EXTM3U\n#EXTINF:5.0,\nhttps://other.example/seg.ts\n"

	got := firstSegmentUrl(base, []byte(body))
	if got == nil || got.String() != "https://other.example/seg.ts" {
		t.Fatalf("expected the absolute segment URL, got %v", got)
	}
}

func TestFirstSegmentUrlEmpty(t *testing.T) {
	base, _ := url.Parse("https://cdn.example/live/index.m3u8")
	if got := firstSegmentUrl(base, []byte("#EXTM3U\n")); got != nil {
		t.Fatalf("expected nil for a playlist with no segments, got %v", got)
	}
	if got := firstSegmentUrl(nil, []byte("#EXTM3U\nseg.ts\n")); got != nil {
		t.Fatalf("expected nil for a nil base, got %v", got)
	}
}

func TestIsNullPacketRun(t *testing.T) {
	// One full null packet (188 bytes: 0x47 sync + 187 zeros).
	single := make([]byte, 188)
	single[0] = 0x47
	if !isNullPacketRun(single) {
		t.Fatal("a single null packet must be detected as a stub")
	}

	// Several null packets.
	multi := make([]byte, 188*4)
	for i := range multi {
		if i%188 == 0 {
			multi[i] = 0x47
		}
	}
	if !isNullPacketRun(multi) {
		t.Fatal("a run of null packets must be detected as a stub")
	}

	// Real payload after the sync byte.
	real := make([]byte, 188*3)
	for i := range real {
		if i%188 == 0 {
			real[i] = 0x47
		} else {
			real[i] = 0xAB
		}
	}
	if isNullPacketRun(real) {
		t.Fatal("a packet with real payload must not be a stub")
	}

	// Truncated (under one packet) counts as a stub.
	if !isNullPacketRun([]byte{0x47, 0x01}) {
		t.Fatal("a sub-packet prefix must count as a stub")
	}
}