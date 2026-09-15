package live_stream

import (
	"bufio"
	"cabrito/types"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var extinfAttrRegex = regexp.MustCompile(`([a-zA-Z-]+)="([^"]*)"`)

// parseM3U parses an extended M3U playlist into channel entries. It supports
// the common tvg-* attributes, #EXTVLCOPT auth-header lines, and the
// "URL|Key1=Val1&Key2=Val2" header-suffix convention used by several IPTV
// playlist generators.
func parseM3U(body []byte) []types.ImportedChannel {
	var channels []types.ImportedChannel

	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var pending *types.ImportedChannel

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "#EXTM3U"):
			continue
		case strings.HasPrefix(line, "#EXTINF:"):
			pending = parseExtinf(line)
		case strings.HasPrefix(line, "#EXTVLCOPT:"):
			if pending != nil {
				applyExtVlcOpt(pending, strings.TrimPrefix(line, "#EXTVLCOPT:"))
			}
		case strings.HasPrefix(line, "#"):
			continue
		default:
			if pending == nil {
				continue
			}

			streamUrl, headers := splitUrlHeaders(line)
			pending.StreamUrl = streamUrl
			for key, values := range headers {
				if len(values) > 0 {
					pending.Headers.Set(key, values[0])
				}
			}

			channels = append(channels, *pending)
			pending = nil
		}
	}

	return channels
}

func parseExtinf(line string) *types.ImportedChannel {
	channel := &types.ImportedChannel{Headers: http.Header{}}

	attrPart := line
	if commaIdx := strings.Index(line, ","); commaIdx != -1 {
		attrPart = line[:commaIdx]
		channel.DisplayName = strings.TrimSpace(line[commaIdx+1:])
	}

	for _, match := range extinfAttrRegex.FindAllStringSubmatch(attrPart, -1) {
		key := strings.ToLower(match[1])
		value := match[2]
		switch key {
		case "tvg-id":
			channel.TvgId = value
		case "tvg-name":
			channel.TvgName = value
		case "tvg-logo":
			channel.TvgLogo = value
		case "group-title":
			channel.GroupTitle = value
		}
	}

	return channel
}

func applyExtVlcOpt(channel *types.ImportedChannel, opt string) {
	parts := strings.SplitN(opt, "=", 2)
	if len(parts) != 2 {
		return
	}

	switch strings.ToLower(strings.TrimSpace(parts[0])) {
	case "http-user-agent":
		channel.Headers.Set("User-Agent", strings.TrimSpace(parts[1]))
	case "http-referrer", "http-referer":
		channel.Headers.Set("Referer", strings.TrimSpace(parts[1]))
	case "http-origin":
		channel.Headers.Set("Origin", strings.TrimSpace(parts[1]))
	case "http-cookie":
		channel.Headers.Set("Cookie", strings.TrimSpace(parts[1]))
	}
}

func splitUrlHeaders(line string) (string, http.Header) {
	headers := http.Header{}

	pipeIdx := strings.Index(line, "|")
	if pipeIdx == -1 {
		return line, headers
	}

	streamUrl := line[:pipeIdx]

	values, err := url.ParseQuery(line[pipeIdx+1:])
	if err != nil {
		return streamUrl, headers
	}

	for key, vals := range values {
		if len(vals) > 0 {
			headers.Set(key, vals[0])
		}
	}

	return streamUrl, headers
}
