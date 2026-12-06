package live_stream

import (
	"bytes"
	"cabrito/types"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/etherlabsio/go-m3u8/m3u8"
)

// redundantStreamBandwidth is used for every synthesized single-rendition
// source of a channel, so they share identical STREAM-INF attributes and
// AVPlayer treats them as redundant failover candidates for the same
// rendition rather than an ABR quality ladder.
const redundantStreamBandwidth = 2000000

func (api *LiveStreamApi) Master(w http.ResponseWriter, r *http.Request) {
	log.Printf("")

	sourceId := r.URL.Query().Get("sourceId")

	channelId := r.PathValue("channelId")

	log.Printf("Openning master stream: %s", channelId)

	if channelId == "" {
		http.Error(w, "Must have channel id", http.StatusInternalServerError)
		return
	}

	var err error
	var sources []types.LiveStreamSource

	if sourceId != "" {
		source, err := api.db.LiveStreamSource.GetBySourceId(sourceId)
		if err != nil {
			http.Error(w, "Failed to fetch channel sources", http.StatusInternalServerError)
			return
		}
		sources = append(sources, source)
	} else {
		sources, err = api.db.LiveStreamSource.GetByChannelId(channelId)
		if err != nil {
			http.Error(w, "Failed to fetch channel sources", http.StatusInternalServerError)
			return
		}
	}

	masterPlaylist := m3u8.NewPlaylist()

	client := &http.Client{}

	for _, source := range sources {
		// A ppv source's stored m3u8 carries a time-boxed indianservers token, so
		// re-resolve a fresh one on demand before using it; fall back to the
		// stored URL if the resolver is unavailable or fails (see ppv-resolve.go).
		if source.ProviderId == "ppv" {
			if fresh, ok := api.resolvePpvSource(r.Context(), source); ok {
				source = fresh
			}
		}

		// An explicitly requested source is always tried, so it can be previewed
		// even while the health tracker has it flagged down or it's blacklisted.
		if sourceId == "" {
			if source.Blacklisted {
				log.Printf("Skipping blacklisted source: %s", source.SourceId)
				continue
			}
			if api.health.IsDown(source.SourceId) {
				log.Printf("Skipping known-down source: %s", source.SourceId)
				continue
			}
		}

		masterUrl, err := url.JoinPath(source.SourceUrl, source.SourceFile)
		if err != nil {
			log.Println("Error creating master url", err)
			continue
		}

		if len(source.SourceQuery) > 0 {
			masterUrl += "?" + source.SourceQuery.Encode()
		}

		log.Printf("URL: %s", masterUrl)

		req, err := http.NewRequest("GET", masterUrl, nil)
		if err != nil {
			log.Println("Error creating request to get master playlist", err)
			continue
		}

		req.Header = source.SourceHeaders

		// Make a GET request to the HLS endpoint
		resp, err := client.Do(req)
		if err != nil {
			log.Println("Failed to fetch HLS file", err)
			api.health.RecordFailure(source.SourceId)
			continue
		}
		defer resp.Body.Close()

		log.Printf("Master Response: %d", resp.StatusCode)

		playlist, err := m3u8.Read(resp.Body)
		if err != nil {
			log.Println("Failed to read HLS file", err)
			api.health.RecordFailure(source.SourceId)
			continue
		}

		api.health.RecordSuccess(source.SourceId)
		api.clearDownSince(source.SourceId)

		// Variant/rendition URIs in the playlist are relative to the URL that
		// SERVED it, not the one we requested: redirector hosts (jmp2.uk →
		// Pluto's stitcher) hand back URIs that only resolve against the
		// final host. Resolve against resp.Request.URL (post-redirect) when
		// there was a redirect, falling back to the source URL otherwise.
		effectiveBase := source.SourceUrl
		if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.String() != masterUrl {
			effectiveBase = resp.Request.URL.String()
		}

		log.Println("Is playlist master: ", playlist.IsMaster())

		if playlist.IsMaster() {
			// Group ids on EXT-X-MEDIA lines (e.g. "Audio") are only unique
			// within one upstream master — two sources of the same channel
			// commonly define the same group name for different renditions.
			// Suffix each source's group ids (and the STREAM-INF attributes
			// that reference them) with the source id so a variant can only
			// ever point at its own source's renditions.
			groupSuffix := "-" + source.SourceId
			for _, item := range playlist.Items {
				switch item := item.(type) {
				case *m3u8.MediaItem:
					// Audio renditions (a separate .m3u8, e.g. CityNews's
					// "5.m3u8") must be re-served through the proxy like a
					// variant, so tokenize their URI. Non-playlist renditions
					// (subtitle .vtt files, ...) can't be proxied, so they
					// stay dropped as they were before this pass-through.
					if item.URI != nil {
						if !strings.HasSuffix(strings.SplitN(*item.URI, "?", 2)[0], ".m3u8") {
							continue
						}

						mediaUrl, err := getStreamInfUrlFrom(&source, effectiveBase, *item.URI)
						if err != nil {
							log.Println("Error parsing media item uri", err)
							continue
						}

						*item.URI = mediaUrl
					}

					item.GroupID += groupSuffix

					masterPlaylist.AppendItem(item)
				case *m3u8.PlaylistItem:
					// Modify the EXT-X-STREAM-INF URI
					playlistUrl, err := getStreamInfUrlFrom(&source, effectiveBase, item.URI)
					if err != nil {
						log.Println("Error parsing playlist uri", err)
						continue
					}

					item.URI = playlistUrl

					for _, group := range []*string{item.Audio, item.ClosedCaptions} {
						if group != nil {
							*group += groupSuffix
						}
					}

					masterPlaylist.AppendItem(item)
				}
			}
		} else {
			playlistUrl, err := getStreamInfUrl(&source, masterUrl)
			if err != nil {
				log.Println("Error parsing playlist uri", err)
				continue
			}

			// A fixed, shared bandwidth across every single-rendition source
			// for this channel - so AVPlayer treats them as redundant
			// failover candidates for the same rendition rather than an ABR
			// quality ladder (per Apple's HLS Authoring Spec).
			item := &m3u8.PlaylistItem{URI: playlistUrl, Bandwidth: redundantStreamBandwidth}

			masterPlaylist.AppendItem(item)
		}

	}

	// A single requested source (the admin preview) gets a real error instead of
	// an empty playlist, so the player can report it rather than spin forever.
	if sourceId != "" && len(masterPlaylist.Items) == 0 {
		http.Error(w, "Source did not return a playable playlist; see the server log", http.StatusBadGateway)
		return
	}

	// Set Content-Type header to "application/vnd.apple.mpegurl"
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")

	// Write the response body to the client
	_, err = w.Write([]byte(masterPlaylist.String()))
	if err != nil {
		http.Error(w, "Failed to write response", http.StatusInternalServerError)
		return
	}
}

// getStreamInfUrl resolves a playlist's variant/rendition URI into a proxied
// URL, resolving relative URIs against the source's stored base URL.
func getStreamInfUrl(source *types.LiveStreamSource, playlistUri string) (string, error) {
	return getStreamInfUrlFrom(source, source.SourceUrl, playlistUri)
}

// getStreamInfUrlFrom is getStreamInfUrl with an explicit resolution base —
// the URL that actually SERVED the playlist (which can differ from the
// requested one when a redirector host like jmp2.uk 302s to the real CDN),
// so relative variant URIs resolve against the host that understands them.
func getStreamInfUrlFrom(source *types.LiveStreamSource, baseUrl string, playlistUri string) (string, error) {
	var uri, err = url.Parse(playlistUri)
	if err != nil {
		log.Println("Error parsing playlist uri", err)
		return "", err
	}

	sourceUrl := playlistUri

	if uri.Host == "" {
		// url.JoinPath percent-encodes the element's reserved characters,
		// turning a variant URI's "?jwt=..." query into a literal "%3Fjwt=..."
		// path segment — upstreams then reject the request (414 URI too long
		// on Pluto's ~3KB-JWT stitcher URLs). Resolve against the base URL
		// the standard way instead: parse both, let url.ResolveReference merge
		// path and query properly. A base stored with a doubled separator
		// ("https://host//", from older ingests) would otherwise resolve to
		// "https://host//audio/..." — an empty path segment upstreams also
		// reject — so collapse it first.
		if idx := strings.Index(baseUrl, "://"); idx >= 0 {
			baseUrl = baseUrl[:idx+3] + strings.ReplaceAll(baseUrl[idx+3:], "//", "/")
		}
		base, baseErr := url.Parse(baseUrl)
		if baseErr != nil {
			log.Println("Error parsing source url", baseErr)
			return "", baseErr
		}
		sourceUrl = base.ResolveReference(uri).String()
		log.Println("sourceUrl: ", sourceUrl)
	}

	liveStreamProxy := types.LiveStreamProxy{
		Url:       sourceUrl,
		Headers:   source.SourceHeaders,
		Query:     source.SourceQuery,
		StreamKey: source.SourceStreamKey,
	}

	streamProxy, err := encodeLiveStreamProxy(&liveStreamProxy)
	if err != nil {
		log.Println("Error getting stream proxy", err)
		return "", err
	}

	filename := source.SourceId + "/index.m3u8"
	playlistUrl := fmt.Sprintf("%s?proxy=%s", filename, streamProxy)

	return playlistUrl, nil
}

func encodeLiveStreamProxy(streamProxy *types.LiveStreamProxy) (string, error) {
	proxyBytes, err := json.Marshal(streamProxy)
	if err != nil {
		return "", err
	}

	jsonString := string(proxyBytes)

	compressed, err := compressString(jsonString)
	if err != nil {
		return "", err
	}

	base64Encoded := base64.URLEncoding.EncodeToString(compressed)

	queryEscaped := url.QueryEscape(base64Encoded)

	return queryEscaped, nil
}

func compressString(input string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte(input)); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
