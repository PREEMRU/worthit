package listing

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html/charset"

	"worthbuying/internal/compare"
)

var (
	ErrLink        = errors.New("invalid listing URL")
	ErrUnavailable = errors.New("listing page unavailable")
	ErrBlocked     = errors.New("listing site denied access")
	ErrNoData      = errors.New("listing fields not found")
	ErrBusy        = errors.New("listing importer busy")
)

const maxHTML = 2 << 20

type Client struct {
	http  *http.Client
	slots chan struct{}
}

func NewClient() *Client {
	transport := &http.Transport{
		DialContext:            dialPublic,
		TLSHandshakeTimeout:    4 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
	}
	return &Client{
		http:  &http.Client{Transport: transport, Timeout: 7 * time.Second, CheckRedirect: checkRedirect},
		slots: make(chan struct{}, 4),
	}
}

func (c *Client) Fetch(ctx context.Context, address string) (Draft, error) {
	if !validURL(address) {
		return Draft{}, ErrLink
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return Draft{}, ErrBusy
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Draft{}, ErrLink
	}
	req.Header.Set("Accept", "text/html")
	req.Header.Set("User-Agent", "WorthBuying-ListingImport/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return Draft{}, ErrUnavailable
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return Draft{}, ErrBlocked
	case http.StatusOK:
	default:
		return Draft{}, ErrUnavailable
	}
	contentType := resp.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return Draft{}, ErrNoData
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTML+1))
	if err != nil || len(body) > maxHTML {
		return Draft{}, ErrUnavailable
	}
	reader, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return Draft{}, ErrUnavailable
	}
	draft := fromHTML(io.LimitReader(reader, maxHTML), strings.TrimSuffix(strings.ToLower(resp.Request.URL.Hostname()), "."))
	if !draft.HasData() {
		return Draft{}, ErrNoData
	}
	return draft, nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 4 || !validURL(req.URL.String()) {
		return ErrLink
	}
	req.Header.Del("Referer")
	return nil
}

func validURL(address string) bool {
	_, ok := compare.ParseSourceURL(address)
	if !ok {
		return false
	}
	link, err := url.Parse(address)
	if err != nil || link.Scheme != "https" || (link.Port() != "" && link.Port() != "443") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(link.Hostname()), ".")
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	// Only DNS names are allowed. The dialer still verifies their addresses.
	return !strings.ContainsAny(host, ":%[]")
}

var deniedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return false
	}
	for _, network := range deniedNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrLink
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", strings.TrimSuffix(host, ".")+".")
	if err != nil || len(addresses) == 0 {
		return nil, ErrUnavailable
	}
	for _, ip := range addresses {
		if !publicIP(ip) {
			return nil, ErrLink
		}
	}

	dialer := net.Dialer{Timeout: 2 * time.Second}
	for _, ip := range addresses {
		// Dial exactly the checked address, without another DNS lookup.
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, ErrUnavailable
}
