package server

import "testing"

func TestResolveSpecBaseURL(t *testing.T) {
	tests := []struct {
		name      string
		baseURL   string
		sourceURL string
		want      string
	}{
		{
			name:      "absolute base url is unchanged",
			baseURL:   "https://api.acme.test/v1",
			sourceURL: "https://docs.acme.test/openapi.json",
			want:      "https://api.acme.test/v1",
		},
		{
			name:      "root relative base url resolves against spec origin",
			baseURL:   "/api/v3",
			sourceURL: "https://petstore3.swagger.io/api/v3/openapi.json",
			want:      "https://petstore3.swagger.io/api/v3",
		},
		{
			name:      "path relative base url resolves against spec directory",
			baseURL:   "api/v1",
			sourceURL: "https://docs.acme.test/specs/openapi.json",
			want:      "https://docs.acme.test/specs/api/v1",
		},
		{
			name:      "relative base url without source url is unchanged",
			baseURL:   "/api/v3",
			sourceURL: "",
			want:      "/api/v3",
		},
		{
			name:      "empty base url is unchanged",
			baseURL:   "",
			sourceURL: "https://petstore3.swagger.io/api/v3/openapi.json",
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveSpecBaseURL(tt.baseURL, tt.sourceURL); got != tt.want {
				t.Fatalf("resolveSpecBaseURL(%q, %q) = %q, want %q", tt.baseURL, tt.sourceURL, got, tt.want)
			}
		})
	}
}
