package cloudflare

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverDomainsUsesDottedDomainNames(t *testing.T) {
	originalBase := cloudflareAPIBase
	originalClient := cloudflareHTTPClient
	defer func() { cloudflareAPIBase = originalBase }()
	defer func() { cloudflareHTTPClient = originalClient }()

	cloudflareAPIBase = "https://api.cloudflare.test"
	cloudflareHTTPClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/client/v4/zones" {
			t.Fatalf("unexpected path: %s", request.URL.String())
		}
		if request.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("unexpected auth header: %q", request.Header.Get("Authorization"))
		}
		body := []byte(`{
			"success": true,
			"result": [
				{"id":"zone-123","name":"Example.COM.","status":"active","type":"full"},
				{"id":"zone-456","name":"api.example.com","status":"pending","type":"partial"}
			]
		}`)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewReader(body)),
		}, nil
	})}

	t.Setenv("CLOUDFLARE_API_TOKEN", "test-token")

	objects, err := discoverDomains(context.Background())
	if err != nil {
		t.Fatalf("discoverDomains: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("objects=%#v", objects)
	}

	if objects[0].ID != "example.com" || objects[0].Reference != "zone-123" || objects[0].EntityType != "dns" || objects[0].EntityClass != "domain" || objects[0].Status != "active" {
		t.Fatalf("bad first domain object: %#v", objects[0])
	}
	if objects[1].ID != "api.example.com" || objects[1].Reference != "zone-456" || objects[1].InstanceType != "cloudflare.zone" || objects[1].InstanceClass != "partial" || objects[1].Status != "pending" {
		t.Fatalf("bad second domain object: %#v", objects[1])
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestReadWranglerToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "default.toml")
	if err := os.WriteFile(path, []byte("oauth_token = \"wrangler-token\"\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	token, err := readWranglerToken(path)
	if err != nil {
		t.Fatalf("readWranglerToken: %v", err)
	}
	if token != "wrangler-token" {
		t.Fatalf("token=%q", token)
	}
}
