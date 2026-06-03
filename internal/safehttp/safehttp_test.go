package safehttp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.0.0.53", "::1",
		"10.0.0.1", "172.16.5.4", "192.168.1.1",
		"169.254.169.254", // cloud metadata
		"fe80::1", "fc00::1", "fd12:3456::1",
		"0.0.0.0", "::",
		"100.64.0.1", // CGNAT
		"224.0.0.1",  // multicast
	}
	for _, s := range blocked {
		if ip := net.ParseIP(s); ip == nil || !IsBlockedIP(ip) {
			t.Errorf("expected %s to be blocked", s)
		}
	}

	allowed := []string{
		"8.8.8.8", "1.1.1.1", "93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, s := range allowed {
		if ip := net.ParseIP(s); ip == nil || IsBlockedIP(ip) {
			t.Errorf("expected %s to be allowed", s)
		}
	}
}

func TestClientRefusesLoopback(t *testing.T) {
	// A real local server: a guarded client must refuse to reach it because it
	// listens on a loopback address.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewGuard(nil).Client(5 * time.Second)
	_, err := client.Get(srv.URL)
	if err == nil {
		t.Fatal("expected guarded client to refuse a loopback URL")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected blocked-address error, got %v", err)
	}
}

func TestClientAllowlistRejectsOtherHosts(t *testing.T) {
	g := NewGuard([]string{"api.allowed.example"})
	// example.com is public but not in the allowlist -> blocked before dialing.
	client := g.Client(3 * time.Second)
	_, err := client.Get("http://example.com/")
	if err == nil || !strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("expected allowlist rejection, got %v", err)
	}
}
