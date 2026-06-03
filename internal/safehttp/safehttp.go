// Package safehttp builds HTTP clients that defend against SSRF when fetching
// user-supplied URLs server-side (e.g. importing an OpenAPI spec by URL, or —
// optionally — calling upstream APIs).
//
// Protection works at dial time: for every connection (including redirects) the
// target host is resolved and each candidate IP is checked against private,
// loopback, link-local, and other reserved ranges. The connection is then made
// to a vetted IP directly, which also closes the DNS-rebinding window between
// validation and dial.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// ErrBlockedAddress is returned when a target resolves only to disallowed
// addresses, or its host is not in the configured allowlist.
var ErrBlockedAddress = errors.New("safehttp: destination address is not allowed")

// cgNAT is the carrier-grade NAT range 100.64.0.0/10, which net.IP has no
// dedicated predicate for.
var cgNAT = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// IsBlockedIP reports whether connecting to ip from a server-side fetcher should
// be refused. It blocks loopback, private (RFC1918 / ULA), link-local
// (incl. the 169.254.169.254 metadata address), CGNAT, unspecified, and
// multicast addresses.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	switch {
	case ip.IsLoopback(),
		ip.IsPrivate(),          // RFC1918 + IPv6 ULA fc00::/7
		ip.IsLinkLocalUnicast(), // 169.254.0.0/16 + fe80::/10
		ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(),
		ip.IsMulticast(),
		ip.IsUnspecified():
		return true
	case cgNAT.Contains(ip):
		return true
	default:
		return false
	}
}

// Guard validates connection targets.
type Guard struct {
	// allow, when non-empty, restricts connections to these exact hostnames
	// (IP checks still apply as defense in depth).
	allow map[string]bool
}

// NewGuard returns a Guard. If allowHosts is non-empty, only those hosts may be
// contacted.
func NewGuard(allowHosts []string) *Guard {
	var allow map[string]bool
	if len(allowHosts) > 0 {
		allow = make(map[string]bool, len(allowHosts))
		for _, h := range allowHosts {
			allow[h] = true
		}
	}
	return &Guard{allow: allow}
}

// Client returns an *http.Client that validates every dialled address and
// rejects non-http(s) redirects.
func (g *Guard) Client(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext:           g.dialContext(dialer),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("safehttp: refusing redirect to %q scheme", req.URL.Scheme)
			}
			return nil
		},
	}
}

// dialContext resolves the host, enforces the allowlist and IP policy, and dials
// the first vetted IP directly.
func (g *Guard) dialContext(dialer *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if g.allow != nil && !g.allow[host] {
			return nil, fmt.Errorf("%w: host %q not in allowlist", ErrBlockedAddress, host)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, ipa := range ips {
			if IsBlockedIP(ipa.IP) {
				lastErr = fmt.Errorf("%w: %s resolves to %s", ErrBlockedAddress, host, ipa.IP)
				continue
			}
			conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipa.IP.String(), port))
			if derr == nil {
				return conn, nil
			}
			lastErr = derr
		}
		if lastErr == nil {
			lastErr = ErrBlockedAddress
		}
		return nil, lastErr
	}
}
