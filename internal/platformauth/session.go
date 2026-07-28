package platformauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const refreshSkew = 30 * time.Second

// Session loads credentials and refreshes them before they expire.
func Session(ctx context.Context, registry string, store Store) (Credentials, Client, error) {
	credentials, err := store.Load(registry)
	if err != nil {
		return Credentials{}, Client{}, err
	}
	key, err := ParseDPoPKey(credentials.PrivateKey)
	if err != nil {
		return Credentials{}, Client{}, fmt.Errorf("load SNAPI credential key: %w", err)
	}
	client := Client{Registry: credentials.Registry, Key: key}
	if time.Now().Add(refreshSkew).Before(credentials.ExpiresAt) {
		return credentials, client, nil
	}
	if credentials.RefreshToken == "" {
		return Credentials{}, Client{}, fmt.Errorf("SNAPI session has expired; run snapi logon")
	}
	tokens, err := client.Refresh(ctx, credentials.RefreshToken)
	if err != nil {
		return Credentials{}, Client{}, fmt.Errorf("refresh SNAPI session: %w", err)
	}
	credentials.AccessToken = tokens.AccessToken
	if tokens.RefreshToken != "" {
		credentials.RefreshToken = tokens.RefreshToken
	}
	credentials.TokenType = tokens.TokenType
	credentials.Scope = tokens.Scope
	credentials.ExpiresAt = time.Now().UTC().Add(time.Duration(tokens.ExpiresIn) * time.Second)
	if tokens.SessionID != "" {
		credentials.SessionID = tokens.SessionID
	}
	if err := store.Save(credentials); err != nil {
		return Credentials{}, Client{}, err
	}
	return credentials, client, nil
}

// Organizations returns the authenticated user's active organizations.
func Organizations(ctx context.Context, registry string, store Store) (json.RawMessage, error) {
	credentials, client, err := Session(ctx, registry, store)
	if err != nil {
		return nil, err
	}
	request, err := client.AuthorizedRequest(ctx, http.MethodGet, "/api/identity/organizations/v1", credentials.AccessToken)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if err := responseError(response); err != nil {
		return nil, err
	}
	var payload json.RawMessage
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// Logout revokes the platform session and then removes the local credentials.
func Logout(ctx context.Context, registry string, store Store) error {
	credentials, err := store.Load(registry)
	if err != nil {
		return err
	}
	key, err := ParseDPoPKey(credentials.PrivateKey)
	if err != nil {
		return fmt.Errorf("load SNAPI credential key: %w", err)
	}
	if credentials.SessionID != "" {
		client := Client{Registry: credentials.Registry, Key: key}
		request, err := client.AuthorizedRequest(ctx, http.MethodPost, "/identity/sessions/logout", credentials.SessionID)
		if err != nil {
			return err
		}
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if err := responseError(response); err != nil {
			return fmt.Errorf("revoke SNAPI session: %w", err)
		}
	}
	return store.Remove(registry)
}
