package formiga

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCheckStreamNullPacketStub serves a master → media → null-packet-segment
// chain (the dead-at-content shape) and verifies checkStream rejects it, while
// a real-payload chain passes.
func TestCheckStreamNullPacketStub(t *testing.T) {
	nullSegment := make([]byte, 188)
	nullSegment[0] = 0x47

	realSegment := make([]byte, 188*50)
	for i := range realSegment {
		if i%188 == 0 {
			realSegment[i] = 0x47
		} else {
			realSegment[i] = 0xAC
		}
	}

	newServer := func(segment []byte) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/master.m3u8":
				w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000\nmedia.m3u8\n"))
			case "/media.m3u8":
				w.Write([]byte("#EXTM3U\n#EXTINF:5.0,\nseg.ts\n"))
			case "/seg.ts":
				w.Write(segment)
			}
		}))
	}

	t.Run("null-packet stub is rejected", func(t *testing.T) {
		srv := newServer(nullSegment)
		defer srv.Close()

		if check := checkStream(context.Background(), srv.Client(), srv.URL+"/master.m3u8", nil); check.OK {
			t.Fatal("a null-packet stub chain must fail checkStream")
		}
	})

	t.Run("real segment passes", func(t *testing.T) {
		srv := newServer(realSegment)
		defer srv.Close()

		if check := checkStream(context.Background(), srv.Client(), srv.URL+"/master.m3u8", nil); !check.OK {
			t.Fatal("a chain with a real-payload segment must pass checkStream")
		}
	})
}
