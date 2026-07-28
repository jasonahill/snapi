package platformauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	ClientID    = "snapi-cli"
	RedirectURI = "snapi://oauth/callback"
	Scope       = "openid profile email platform"
)

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	SessionID    string `json:"session_id"`
}

type Client struct {
	Registry string
	HTTP     *http.Client
	Key      *DPoPKey
}

var defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}

func (c Client) Exchange(ctx context.Context, code, verifier string) (TokenResponse, error) {
	return c.token(ctx, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {ClientID}, "code": {code},
		"redirect_uri": {RedirectURI}, "code_verifier": {verifier},
	})
}

func (c Client) Refresh(ctx context.Context, refreshToken string) (TokenResponse, error) {
	return c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {ClientID}, "refresh_token": {refreshToken}})
}

func (c Client) token(ctx context.Context, values url.Values) (TokenResponse, error) {
	target := strings.TrimRight(c.Registry, "/") + "/oauth2/token"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		return TokenResponse{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	proof, err := c.Key.Proof(http.MethodPost, target, "")
	if err != nil {
		return TokenResponse{}, err
	}
	request.Header.Set("DPoP", proof)
	response, err := c.httpClient().Do(request)
	if err != nil {
		return TokenResponse{}, err
	}
	defer response.Body.Close()
	if err := responseError(response); err != nil {
		return TokenResponse{}, err
	}
	var tokens TokenResponse
	if err := json.NewDecoder(response.Body).Decode(&tokens); err != nil {
		return TokenResponse{}, err
	}
	return tokens, nil
}

func (c Client) AuthorizedRequest(ctx context.Context, method, path, token string) (*http.Request, error) {
	target := strings.TrimRight(c.Registry, "/") + path
	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "DPoP "+token)
	proof, err := c.Key.Proof(method, target, token)
	if err != nil {
		return nil, err
	}
	request.Header.Set("DPoP", proof)
	return request, nil
}

func (c Client) Do(request *http.Request) (*http.Response, error) { return c.httpClient().Do(request) }

func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTPClient
}

func responseError(response *http.Response) error {
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	var payload struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload)
	if payload.Error == "" {
		payload.Error = response.Status
	}
	if payload.Description != "" {
		return fmt.Errorf("%s: %s", payload.Error, payload.Description)
	}
	return fmt.Errorf("%s", payload.Error)
}
