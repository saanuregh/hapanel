package ha

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	artTimeout = 10 * time.Second
	maxArtBody = 2 * 1024 * 1024
)

// ArtBase is the HTTP/HTTPS origin derived from Home Assistant's WebSocket URL.
type ArtBase struct {
	TLS  bool
	Host string // Without the brackets of an IPv6 literal.
	Port uint16
}

func (b ArtBase) authority() string {
	host := b.Host
	if strings.ContainsRune(host, ':') {
		host = "[" + host + "]"
	}
	if (b.TLS && b.Port == 443) || (!b.TLS && b.Port == 80) {
		return host
	}
	return host + ":" + strconv.Itoa(int(b.Port))
}

func (b ArtBase) scheme() string {
	if b.TLS {
		return "https"
	}
	return "http"
}

// ParseArtBase derives HA's HTTP origin from a ws:// or wss:// WebSocket URL.
func ParseArtBase(haURL string) (ArtBase, bool) {
	var tls bool
	var rest string
	if after, ok := strings.CutPrefix(haURL, "wss://"); ok {
		tls = true
		rest = after
	} else if after, ok := strings.CutPrefix(haURL, "ws://"); ok {
		tls = false
		rest = after
	} else {
		return ArtBase{}, false
	}

	authority := rest
	if idx := strings.IndexAny(rest, "/?#"); idx >= 0 {
		authority = rest[:idx]
	}

	var host, portStr string
	var hasPort bool
	if strings.HasPrefix(authority, "[") {
		literal := authority[1:]
		h, after, ok := strings.Cut(literal, "]")
		if !ok {
			return ArtBase{}, false
		}
		host = h
		if after != "" {
			p, ok := strings.CutPrefix(after, ":")
			if !ok {
				return ArtBase{}, false
			}
			portStr = p
			hasPort = true
		}
	} else if idx := strings.LastIndexByte(authority, ':'); idx >= 0 {
		host = authority[:idx]
		portStr = authority[idx+1:]
		hasPort = true
	} else {
		host = authority
	}

	if host == "" || strings.ContainsRune(host, '@') {
		return ArtBase{}, false
	}

	var port uint16
	if hasPort {
		p, err := strconv.ParseUint(portStr, 10, 16)
		if err != nil {
			return ArtBase{}, false
		}
		port = uint16(p)
	} else if tls {
		port = 443
	} else {
		port = 80
	}

	return ArtBase{TLS: tls, Host: host, Port: port}, true
}

// FetchArt downloads a media player's entity_picture from HA's own origin.
// path must be a relative "/" path with no whitespace or control characters.
// Errors never include path because it carries an HA access token.
func FetchArt(ctx context.Context, base ArtBase, path string) ([]byte, error) {
	if !isSafeArtPath(path) {
		return nil, errors.New("entity_picture is not a plain path on HA")
	}

	parsed, err := url.ParseRequestURI(path)
	if err != nil {
		return nil, errors.New("entity_picture is not a valid path on HA")
	}
	// Force same-origin scheme and host so no path trick can target another host.
	parsed.Scheme = base.scheme()
	parsed.Host = base.authority()
	parsed.User = nil

	reqCtx, cancel := context.WithTimeout(ctx, artTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, errors.New("build album art request failed")
	}
	req.Host = base.authority()
	req.Header.Set("Connection", "close")

	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: (&net.Dialer{
			Timeout: artTimeout,
		}).DialContext,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   artTimeout,
		// Never follow redirects so HA cannot redirect the fetch to an external host.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, sanitizeHTTPError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %s", resp.Status)
	}
	if resp.ContentLength > maxArtBody {
		return nil, fmt.Errorf("picture over %d MiB", maxArtBody/(1024*1024))
	}

	// Read one byte past maxArtBody to distinguish exact-size from oversized responses.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxArtBody+1))
	if err != nil {
		return nil, fmt.Errorf("read failed: %w", sanitizeHTTPError(err))
	}
	if len(data) > maxArtBody {
		return nil, fmt.Errorf("picture over %d MiB", maxArtBody/(1024*1024))
	}
	if resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength {
		return nil, fmt.Errorf("got %d of %d bytes the answer announced", len(data), resp.ContentLength)
	}
	return data, nil
}

func isSafeArtPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return false
	}
	for _, r := range path {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// sanitizeHTTPError strips *url.Error wrappers so the path and its access token are never logged.
func sanitizeHTTPError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}
	return err
}
