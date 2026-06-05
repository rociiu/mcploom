package server

import "testing"

func TestEndpointPathID(t *testing.T) {
	got := endpointPathID("acme-inc-ab12", "7f5c9a2b")
	if got != "acme-inc-ab12-7f5c9a2b" {
		t.Fatalf("endpointPathID = %q", got)
	}
	if got := endpointPathID("", "7f5c9a2b"); got != "7f5c9a2b" {
		t.Fatalf("endpointPathID without slug = %q", got)
	}
}

func TestEndpointPublicIDFromPathID(t *testing.T) {
	tests := map[string]string{
		"acme-inc-ab12-7f5c9a2b": "7f5c9a2b",
		"7f5c9a2b":               "7f5c9a2b",
		"bad-trailing-":          "bad-trailing-",
	}
	for in, want := range tests {
		if got := endpointPublicIDFromPathID(in); got != want {
			t.Fatalf("endpointPublicIDFromPathID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEndpointSlugFromPathID(t *testing.T) {
	tests := map[string]string{
		"acme-inc-ab12-7f5c9a2b": "acme-inc-ab12",
		"7f5c9a2b":               "",
		"bad-trailing-":          "",
	}
	for in, want := range tests {
		if got := endpointSlugFromPathID(in); got != want {
			t.Fatalf("endpointSlugFromPathID(%q) = %q, want %q", in, got, want)
		}
	}
}
