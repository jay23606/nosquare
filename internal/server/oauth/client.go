// Package oauth finds out who an AI client is, before a person allows it anything.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Client is a program that asks for access.
type Client struct {
	ID, Name     string
	RedirectURIs []string
}

// ErrClient means that there is no usable document at the address a client names as its id.
var ErrClient = errors.New("the client cannot be identified")

const (
	documentSize = 64 << 10
	patience     = 5 * time.Second
	longest      = 24 * time.Hour
	shortest     = 5 * time.Minute
	maxCached    = 200
	maxFetches   = 4 // at a time
	maxID        = 500
)

// Fetcher reads the documents that clients publish about themselves (OAuth Client ID Metadata Documents). The address
// comes from a stranger, so it may only lead to a public server.
type Fetcher struct {
	HTTP *http.Client
	Now  func() time.Time

	fetches chan struct{}
	mu      sync.Mutex
	known   map[string]cached
}

type cached struct {
	client Client
	until  time.Time
}

// NewFetcher returns a fetcher that connects to public addresses only.
func NewFetcher() *Fetcher {
	dialer := &net.Dialer{Timeout: patience, Control: onlyPublic}
	return &Fetcher{Now: time.Now, fetches: make(chan struct{}, maxFetches), known: map[string]cached{}, HTTP: &http.Client{
		Timeout:       patience,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{ // no Proxy: it would connect wherever the name leads
			DialContext: dialer.DialContext, DisableKeepAlives: true, TLSHandshakeTimeout: patience,
			ResponseHeaderTimeout: patience, MaxResponseHeaderBytes: 16 << 10,
		},
	}}
}

// onlyPublic runs after the name was resolved, for the very address the connection goes to. A name that changes its
// address between check and use gains nothing.
func onlyPublic(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || target.Port() != 443 || !Public(target.Addr()) {
		return ErrClient
	}
	return nil
}

// special are networks that are not private in the sense of the standard library, but not the public internet either.
var special = func() (list []netip.Prefix) {
	for _, text := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "fec0::/10",
	} {
		list = append(list, netip.MustParsePrefix(text))
	}
	return list
}()

// Public tells whether an address belongs to the public internet.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && a.Zone() == "" &&
		!slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(a) })
}

// IsDocument tells whether a client id is the address of a document.
func IsDocument(id string) bool {
	u, err := url.Parse(id)
	return err == nil && len(id) <= maxID && u.Scheme == "https" && u.Host != "" && u.Port() == "" && u.User == nil &&
		!strings.Contains(id, "#") && len(u.Path) > 1 && u.String() == id && !slices.ContainsFunc(strings.Split(u.EscapedPath(), "/"),
		func(part string) bool { return part == "." || part == ".." })
}

// Client reads the document of a client, or remembers it.
func (f *Fetcher) Client(ctx context.Context, id string) (Client, error) {
	if !IsDocument(id) {
		return Client{}, ErrClient
	}
	f.mu.Lock()
	c, ok := f.known[id]
	f.mu.Unlock()
	if ok && f.Now().Before(c.until) {
		return c.client, nil
	}
	select {
	case f.fetches <- struct{}{}:
		defer func() { <-f.fetches }()
	case <-ctx.Done():
		return Client{}, ctx.Err()
	}
	client, valid, err := f.fetch(ctx, id)
	if err != nil {
		return Client{}, errors.Join(ErrClient, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.known) >= maxCached { // rare; whoever is asked for again is fetched again
		clear(f.known)
	}
	f.known[id] = cached{client, f.Now().Add(valid)}
	return client, nil
}

func (f *Fetcher) fetch(ctx context.Context, id string) (Client, time.Duration, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return Client{}, 0, err
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "oauth-client-metadata")
	response, err := f.HTTP.Do(r)
	if err != nil {
		return Client{}, 0, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return Client{}, 0, errors.New("status " + strconv.Itoa(response.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, documentSize+1))
	if err != nil || len(data) > documentSize {
		return Client{}, 0, errors.New("too large or cut off")
	}
	var document struct {
		ID           string   `json:"client_id"`
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		Auth         string   `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return Client{}, 0, errors.New("no JSON")
	}
	if document.ID != id {
		return Client{}, 0, errors.New("the document belongs to another client")
	}
	if document.Auth != "" && document.Auth != "none" {
		return Client{}, 0, errors.New("the client does not use the method none")
	}
	c := Client{ID: id, Name: document.Name, RedirectURIs: document.RedirectURIs}
	if err := c.Check(); err != nil {
		return Client{}, 0, err
	}
	return c, lifetime(response.Header.Get("Cache-Control")), nil
}

func lifetime(control string) time.Duration {
	valid := shortest
	for part := range strings.SplitSeq(control, ",") {
		if seconds, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(part)), "max-age="); ok {
			if n, err := strconv.Atoi(seconds); err == nil && n > 0 {
				valid = time.Duration(min(n, int(longest/time.Second))) * time.Second
			}
		}
	}
	return max(valid, shortest)
}

// Check refuses what no honest client needs.
func (c Client) Check() error {
	if len(c.RedirectURIs) == 0 || len(c.RedirectURIs) > 20 {
		return errors.New("1 to 20 redirect addresses are needed")
	}
	for _, uri := range c.RedirectURIs {
		if _, err := redirect(uri); err != nil {
			return err
		}
	}
	return nil
}

func redirect(uri string) (*url.URL, error) {
	u, err := url.Parse(uri)
	if err != nil || len(uri) > maxID || u.Host == "" || u.User != nil || strings.Contains(uri, "#") ||
		strings.ContainsAny(uri, " ;,'\"\\\r\n\t") || // it becomes part of a header
		u.Scheme != "https" && (u.Scheme != "http" || !Loopback(u)) {
		return nil, errors.New("a redirect address has to be https, or http on the computer of the person")
	}
	return u, nil
}

// Loopback tells whether an address is on the computer of the person who uses it.
func Loopback(u *url.URL) bool {
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Redirect returns the address a client asks for if it is one of its own. On the computer of the person the port does
// not matter, because programs take a free one.
func (c Client) Redirect(uri string) (*url.URL, bool) {
	asked, err := redirect(uri)
	if err != nil {
		return nil, false
	}
	return asked, slices.ContainsFunc(c.RedirectURIs, func(own string) bool {
		if own == uri {
			return true
		}
		u, err := url.Parse(own)
		if err != nil || u.Scheme != "http" || asked.Scheme != "http" || !Loopback(u) || !Loopback(asked) {
			return false
		}
		a, b := *u, *asked
		a.Host, b.Host = u.Hostname(), asked.Hostname()
		return a.String() == b.String()
	})
}
