package internal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const DefaultBaseURL = "https://agentgif.com"

// Client is the AgentGIF API client.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewClient creates a client with the stored API key.
func NewClient() *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		APIKey:     GetAPIKey(),
		HTTPClient: http.DefaultClient,
	}
}

// APIError represents an API error response.
type APIError struct {
	Message string
	Status  int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.Status, e.Message)
}

func (c *Client) doRequest(method, path string, body io.Reader) ([]byte, error) {
	u := c.BaseURL + "/api/v1" + path
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Token "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		msg := string(data)
		var obj map[string]interface{}
		if json.Unmarshal(data, &obj) == nil {
			if e, ok := obj["error"].(string); ok {
				msg = e
			} else if d, ok := obj["detail"].(string); ok {
				msg = d
			}
		}
		return nil, &APIError{Message: msg, Status: resp.StatusCode}
	}
	return data, nil
}

// Whoami returns the current user info.
func (c *Client) Whoami() (map[string]interface{}, error) {
	data, err := c.doRequest("GET", "/users/me/", nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// Search searches public GIFs.
func (c *Client) Search(query string) (map[string]interface{}, error) {
	data, err := c.doRequest("GET", "/search/?q="+url.QueryEscape(query), nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// ListGifs lists the user's GIFs.
func (c *Client) ListGifs(repo string) (map[string]interface{}, error) {
	path := "/gifs/me/"
	if repo != "" {
		path += "?repo=" + url.QueryEscape(repo)
	}
	data, err := c.doRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// GetGif returns GIF details.
func (c *Client) GetGif(gifID string) (map[string]interface{}, error) {
	data, err := c.doRequest("GET", "/gifs/"+gifID+"/", nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// EmbedCodes returns embed codes for a GIF by extracting from the GIF detail response.
func (c *Client) EmbedCodes(gifID string) (map[string]string, error) {
	gif, err := c.GetGif(gifID)
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	if embed, ok := gif["embed"].(map[string]interface{}); ok {
		for k, v := range embed {
			if s, ok := v.(string); ok {
				result[k] = s
			}
		}
	}
	return result, nil
}

// UpdateGif updates a GIF's metadata.
func (c *Client) UpdateGif(gifID string, fields map[string]string) (map[string]interface{}, error) {
	body, _ := json.Marshal(fields)
	data, err := c.doRequest("PATCH", "/gifs/"+gifID+"/", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// DeleteGif deletes a GIF.
func (c *Client) DeleteGif(gifID string) error {
	_, err := c.doRequest("DELETE", "/gifs/"+gifID+"/", nil)
	return err
}

// Upload uploads a GIF file.
func (c *Client) Upload(gifPath string, opts map[string]string) (map[string]interface{}, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	// GIF file
	f, err := os.Open(gifPath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", gifPath, err)
	}
	defer f.Close()
	part, err := w.CreateFormFile("gif", filepath.Base(gifPath))
	if err != nil {
		return nil, err
	}
	io.Copy(part, f)

	// Optional fields
	for k, v := range opts {
		if v != "" {
			w.WriteField(k, v)
		}
	}

	// Cast file
	if castPath, ok := opts["cast_path"]; ok && castPath != "" {
		cf, err := os.Open(castPath)
		if err == nil {
			cp, _ := w.CreateFormFile("cast", filepath.Base(castPath))
			io.Copy(cp, cf)
			cf.Close()
		}
	}

	w.Close()

	u := c.BaseURL + "/api/v1/gifs/"
	req, _ := http.NewRequest("POST", u, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Token "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return nil, &APIError{Message: string(data), Status: resp.StatusCode}
	}

	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// BadgeURL generates a badge URL and embed codes.
func (c *Client) BadgeURL(provider, pkg string, opts map[string]string) (map[string]string, error) {
	params := url.Values{}
	params.Set("provider", provider)
	params.Set("package", pkg)
	for k, v := range opts {
		if v != "" {
			params.Set(k, v)
		}
	}
	data, err := c.doRequest("GET", "/badge-url/?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var result map[string]string
	json.Unmarshal(data, &result)
	return result, nil
}

// BadgeThemes lists available badge themes.
func (c *Client) BadgeThemes() (map[string]interface{}, error) {
	data, err := c.doRequest("GET", "/themes/badges/", nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// CLIVersion returns the latest CLI version info.
func (c *Client) CLIVersion() (map[string]string, error) {
	data, err := c.doRequest("GET", "/cli/version/", nil)
	if err != nil {
		return nil, err
	}
	var result map[string]string
	json.Unmarshal(data, &result)
	return result, nil
}

// DeviceAuth starts the device auth flow.
func (c *Client) DeviceAuth() (map[string]interface{}, error) {
	data, err := c.doRequest("POST", "/auth/device/", strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// GenerateTape starts a tape generation job.
func (c *Client) GenerateTape(payload map[string]interface{}) (map[string]interface{}, error) {
	body, _ := json.Marshal(payload)
	data, err := c.doRequest("POST", "/gifs/generate/", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// GenerateStatus returns the status of a tape generation job.
func (c *Client) GenerateStatus(jobID string) (map[string]interface{}, error) {
	data, err := c.doRequest("GET", "/gifs/generate/"+jobID+"/", nil)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result, nil
}

// DeviceToken polls for the device token.
func (c *Client) DeviceToken(deviceCode string) (map[string]interface{}, int, error) {
	body := fmt.Sprintf(`{"device_code":"%s"}`, deviceCode)
	u := c.BaseURL + "/api/v1/auth/device/token/"
	req, _ := http.NewRequest("POST", u, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	respData, _ := io.ReadAll(resp.Body)

	var result map[string]interface{}
	json.Unmarshal(respData, &result)
	return result, resp.StatusCode, nil
}
