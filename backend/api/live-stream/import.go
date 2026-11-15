package live_stream

import (
	"cabrito/types"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// ImportPlaylist fetches an external M3U playlist and upserts its channels as
// LiveStreamSource rows. When an entry's tvg-id matches an existing catalog
// channel, the source is linked to it (enabling multi-source failover on that
// channel). Otherwise a minimal channel entry is auto-created so the channel
// is still usable, namespaced by providerId so it can't collide with the
// iptv-org catalog or another provider's import.
func (api *LiveStreamApi) ImportPlaylist(w http.ResponseWriter, r *http.Request) {
	var req types.ImportPlaylistRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.ProviderId == "" || req.PlaylistUrl == "" {
		http.Error(w, "providerId and playlistUrl are required", http.StatusBadRequest)
		return
	}

	client := &http.Client{}

	httpReq, err := http.NewRequest("GET", req.PlaylistUrl, nil)
	if err != nil {
		http.Error(w, "Error creating request", http.StatusInternalServerError)
		return
	}
	httpReq.Header = req.Headers

	resp, err := client.Do(httpReq)
	if err != nil {
		http.Error(w, "Failed to fetch playlist", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read playlist", http.StatusInternalServerError)
		return
	}

	entries := ParseM3U(body)
	if len(entries) == 0 {
		http.Error(w, "No channels found in playlist", http.StatusUnprocessableEntity)
		return
	}

	result := types.ImportPlaylistResult{ChannelsFound: len(entries)}
	sourceIds := make([]string, 0, len(entries))

	for _, entry := range entries {
		if entry.StreamUrl == "" {
			continue
		}

		sourceId := hashSourceId(req.ProviderId, entry.StreamUrl)
		sourceIds = append(sourceIds, sourceId)

		channelId, created, linked := api.resolveChannel(req.ProviderId, &entry)
		if channelId == "" {
			continue
		}
		if created {
			result.ChannelsCreated++
		}
		if linked {
			result.ChannelsLinked++
		}

		source := buildLiveStreamSource(sourceId, channelId, req.ProviderId, &entry)

		if err := api.db.LiveStreamSource.ImportUpsert(&source); err != nil {
			log.Printf("import: error upserting source %s: %v", sourceId, err)
		}
	}

	removed, err := api.db.LiveStreamSource.DeleteStaleForProvider(req.ProviderId, sourceIds)
	if err != nil {
		log.Printf("import: error deleting stale sources for provider %s: %v", req.ProviderId, err)
	}
	result.SourcesRemoved = int(removed)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// resolveChannel returns the channel id an entry should be linked to, along
// with whether a new catalog channel was created and whether it was linked to
// a pre-existing one.
func (api *LiveStreamApi) resolveChannel(providerId string, entry *types.ImportedChannel) (channelId string, created bool, linked bool) {
	if entry.TvgId != "" {
		exists, err := api.db.LiveStreamChannel.Exists(entry.TvgId)
		if err == nil && exists {
			return entry.TvgId, false, true
		}
	}

	slug := slugify(firstNonEmpty(entry.TvgId, entry.TvgName, entry.DisplayName))
	if slug == "" {
		return "", false, false
	}
	channelId = providerId + "." + slug

	alreadyExists, err := api.db.LiveStreamChannel.Exists(channelId)
	if err != nil {
		log.Printf("import: error checking channel %s: %v", channelId, err)
	}

	channelName := firstNonEmpty(entry.TvgName, entry.DisplayName, channelId)
	if err := api.db.LiveStreamChannel.UpsertMinimal(channelId, channelName, entry.TvgLogo, "", ""); err != nil {
		log.Printf("import: error upserting channel %s: %v", channelId, err)
		return "", false, false
	}

	return channelId, !alreadyExists, false
}

func buildLiveStreamSource(sourceId, channelId, providerId string, entry *types.ImportedChannel) types.LiveStreamSource {
	source := types.LiveStreamSource{
		SourceId:      sourceId,
		ChannelId:     channelId,
		ProviderId:    providerId,
		ChannelName:   firstNonEmpty(entry.TvgName, entry.DisplayName),
		ChannelUrl:    entry.StreamUrl,
		SourceHeaders: entry.Headers,
	}

	if source.SourceHeaders == nil {
		source.SourceHeaders = http.Header{}
	}

	if parsedURL, err := url.Parse(entry.StreamUrl); err == nil {
		source.SourceUrl = parsedURL.Scheme + "://" + parsedURL.Host + path.Dir(parsedURL.Path) + "/"
		source.SourceFile = path.Base(parsedURL.Path)
		source.SourceQuery = parsedURL.Query()
	} else {
		source.SourceUrl = entry.StreamUrl
	}

	return source
}

func hashSourceId(providerId, streamUrl string) string {
	sum := md5.Sum([]byte(providerId + "|" + streamUrl))
	return hex.EncodeToString(sum[:])
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(value string) string {
	slug := nonSlugChars.ReplaceAllString(strings.ToLower(value), "-")
	return strings.Trim(slug, "-")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
