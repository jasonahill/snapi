package platformauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type socketRegistration struct {
	Type                string `json:"type"`
	Key                 string `json:"key"`
	State               string `json:"state"`
	Scope               string `json:"scope"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
}

type socketMessage struct {
	Type             string    `json:"type"`
	AuthorizationURL string    `json:"authorization_url"`
	ExpiresAt        time.Time `json:"expires_at"`
	Code             string    `json:"code"`
	State            string    `json:"state"`
	Error            string    `json:"error"`
}

type BrowserOpener func(string) error

func Logon(ctx context.Context, registry string, store Store, open BrowserOpener) (Credentials, error) {
	registry = strings.TrimRight(registry, "/")
	parsed, err := url.Parse(registry)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return Credentials{}, fmt.Errorf("registry must be an absolute HTTPS URL")
	}
	key, err := NewDPoPKey()
	if err != nil {
		return Credentials{}, err
	}
	verifier, err := randomValue(32)
	if err != nil {
		return Credentials{}, err
	}
	challengeSum := sha256.Sum256([]byte(verifier))
	state, err := randomValue(32)
	if err != nil {
		return Credentials{}, err
	}
	authorizationKey, err := randomValue(32)
	if err != nil {
		return Credentials{}, err
	}
	parsed.Scheme = "wss"
	parsed.Path = "/identity/cli/authorizations/connect"
	parsed.RawQuery = ""
	connection, _, err := websocket.Dial(ctx, parsed.String(), &websocket.DialOptions{HTTPClient: defaultHTTPClient})
	if err != nil {
		return Credentials{}, fmt.Errorf("connect to SNAPI authorization: %w", err)
	}
	defer connection.CloseNow()
	if err := wsjson.Write(ctx, connection, socketRegistration{
		Type: "register", Key: authorizationKey, State: state, Scope: Scope,
		CodeChallenge: base64.RawURLEncoding.EncodeToString(challengeSum[:]), CodeChallengeMethod: "S256",
	}); err != nil {
		return Credentials{}, err
	}
	var ready socketMessage
	if err := wsjson.Read(ctx, connection, &ready); err != nil {
		return Credentials{}, err
	}
	if ready.Type != "ready" || ready.AuthorizationURL == "" {
		return Credentials{}, fmt.Errorf("platform rejected SNAPI authorization: %s", ready.Error)
	}
	if err := open(ready.AuthorizationURL); err != nil {
		return Credentials{}, fmt.Errorf("open browser: %w\nauthorize SNAPI at %s", err, ready.AuthorizationURL)
	}
	var authorized socketMessage
	if err := wsjson.Read(ctx, connection, &authorized); err != nil {
		return Credentials{}, err
	}
	if authorized.Type != "authorized" || authorized.Code == "" {
		return Credentials{}, fmt.Errorf("SNAPI authorization was not approved: %s", authorized.Error)
	}
	if authorized.State != state {
		return Credentials{}, fmt.Errorf("SNAPI authorization state mismatch")
	}
	client := Client{Registry: registry, Key: key}
	tokens, err := client.Exchange(ctx, authorized.Code, verifier)
	if err != nil {
		return Credentials{}, fmt.Errorf("exchange SNAPI authorization: %w", err)
	}
	privateKey, err := key.Encode()
	if err != nil {
		return Credentials{}, err
	}
	now := time.Now().UTC()
	credentials := Credentials{
		Registry: registry, ClientID: ClientID, AccessToken: tokens.AccessToken,
		RefreshToken: tokens.RefreshToken, TokenType: tokens.TokenType, Scope: tokens.Scope,
		ExpiresAt: now.Add(time.Duration(tokens.ExpiresIn) * time.Second), SessionID: tokens.SessionID,
		PrivateKey: privateKey, AuthorizedAt: now,
	}
	if err := store.Save(credentials); err != nil {
		return Credentials{}, err
	}
	return credentials, nil
}

func randomValue(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}
