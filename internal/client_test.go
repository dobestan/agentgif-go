package internal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAPIError(t *testing.T) {
	err := &APIError{Message: "Not found", Status: 404}
	want := "API error 404: Not found"
	if err.Error() != want {
		t.Errorf("APIError.Error() = %q, want %q", err.Error(), want)
	}
}

func TestClientDefaultBaseURL(t *testing.T) {
	if DefaultBaseURL != "https://agentgif.com" {
		t.Errorf("DefaultBaseURL = %q, want %q", DefaultBaseURL, "https://agentgif.com")
	}
}

func TestClientSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if !strings.Contains(r.URL.Path, "/api/v1/search/") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query().Get("q")
		if q != "docker" {
			t.Errorf("query = %q, want %q", q, "docker")
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"count":   1,
			"results": []interface{}{map[string]interface{}{"id": "abc12345", "title": "Docker Build"}},
		})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}
	data, err := client.Search("docker")
	if err != nil {
		t.Fatal(err)
	}
	if data["count"].(float64) != 1 {
		t.Errorf("count = %v, want 1", data["count"])
	}
}

func TestClientWhoami(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/users/me/" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Token test-key" {
			t.Errorf("Authorization = %q, want %q", auth, "Token test-key")
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"username":     "testuser",
			"display_name": "Test User",
			"upload_count": 5.0,
		})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "test-key", HTTPClient: server.Client()}
	data, err := client.Whoami()
	if err != nil {
		t.Fatal(err)
	}
	if data["username"] != "testuser" {
		t.Errorf("username = %v, want testuser", data["username"])
	}
}

func TestClientHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}
	_, err := client.GetGif("nonexistent")
	if err == nil {
		t.Fatal("expected error for 404")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Status != 404 {
		t.Errorf("status = %d, want 404", apiErr.Status)
	}
}

func TestClientBadgeURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("provider") != "pypi" {
			t.Errorf("provider = %q, want pypi", q.Get("provider"))
		}
		if q.Get("package") != "colorfyi" {
			t.Errorf("package = %q, want colorfyi", q.Get("package"))
		}
		json.NewEncoder(w).Encode(map[string]string{
			"url":      "https://agentgif.com/badge/pypi/colorfyi/version.svg",
			"markdown": "![Version](https://agentgif.com/badge/pypi/colorfyi/version.svg)",
			"html":     `<img src="https://agentgif.com/badge/pypi/colorfyi/version.svg" alt="Version">`,
			"img":      `<img src="https://agentgif.com/badge/pypi/colorfyi/version.svg">`,
		})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}
	data, err := client.BadgeURL("pypi", "colorfyi", map[string]string{"metric": "version"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(data["url"], "badge/pypi/colorfyi") {
		t.Errorf("url missing expected path: %s", data["url"])
	}
}

func TestBadgeURLEncoding(t *testing.T) {
	params := url.Values{}
	params.Set("provider", "npm")
	params.Set("package", "@fyipedia/colorfyi")
	encoded := params.Encode()
	if !strings.Contains(encoded, "provider=npm") {
		t.Errorf("missing provider=npm in %s", encoded)
	}
	if !strings.Contains(encoded, "package=%40fyipedia%2Fcolorfyi") {
		t.Errorf("scoped package not encoded correctly in %s", encoded)
	}
}

func TestClientEmbedCodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// EmbedCodes calls GetGif, which hits /api/v1/gifs/{id}/
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    "abc12345",
			"title": "Test GIF",
			"embed": map[string]interface{}{
				"markdown": "![GIF](https://agentgif.com/g/abc12345)",
				"html":     `<img src="...">`,
				"iframe":   `<iframe src="...">`,
				"script":   `<script src="...">`,
			},
		})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}
	codes, err := client.EmbedCodes("abc12345")
	if err != nil {
		t.Fatal(err)
	}
	if codes["markdown"] == "" {
		t.Error("expected markdown embed code")
	}
}

func TestClientListGifs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo := r.URL.Query().Get("repo")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"count":   2,
			"results": []interface{}{},
			"filter":  repo,
		})
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTPClient: server.Client()}

	// Without repo filter
	data, err := client.ListGifs("")
	if err != nil {
		t.Fatal(err)
	}
	if data["count"].(float64) != 2 {
		t.Errorf("count = %v, want 2", data["count"])
	}

	// With repo filter
	data, err = client.ListGifs("myrepo")
	if err != nil {
		t.Fatal(err)
	}
	if data["filter"] != "myrepo" {
		t.Errorf("filter = %v, want myrepo", data["filter"])
	}
}
