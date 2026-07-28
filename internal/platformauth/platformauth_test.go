package platformauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestLogonConnectsBeforeOpeningBrowserAndStoresCredentials(t *testing.T) {
	var registered socketRegistration
	mux := http.NewServeMux()
	mux.HandleFunc("GET /identity/cli/authorizations/connect", func(w http.ResponseWriter, r *http.Request) {
		connection, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer connection.CloseNow()
		if err := wsjson.Read(r.Context(), connection, &registered); err != nil {
			t.Error(err)
			return
		}
		_ = wsjson.Write(r.Context(), connection, socketMessage{Type: "ready", AuthorizationURL: "https://example.test/approve?key=" + registered.Key})
		_ = wsjson.Write(r.Context(), connection, socketMessage{Type: "authorized", Code: "one-time-code", State: registered.State})
	})
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("DPoP") == "" {
			t.Error("token exchange did not include DPoP proof")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("code") != "one-time-code" || r.Form.Get("code_verifier") == "" {
			t.Errorf("unexpected token form: %v", r.Form)
		}
		_ = json.NewEncoder(w).Encode(TokenResponse{AccessToken: "access", RefreshToken: "refresh", TokenType: "DPoP", ExpiresIn: 300, Scope: Scope, SessionID: "session"})
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	originalHTTPClient := defaultHTTPClient
	defaultHTTPClient = server.Client()
	defer func() { defaultHTTPClient = originalHTTPClient }()

	store := Store{Root: t.TempDir()}
	opened := ""
	credentials, err := Logon(context.Background(), server.URL, store, func(target string) error {
		opened = target
		if registered.Key == "" {
			t.Error("browser opened before websocket registration")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(opened, registered.Key) || credentials.AccessToken != "access" {
		t.Fatalf("opened=%q credentials=%+v", opened, credentials)
	}
	loaded, err := store.Load(server.URL)
	if err != nil || loaded.PrivateKey == "" || loaded.RefreshToken != "refresh" {
		t.Fatalf("stored credentials=%+v error=%v", loaded, err)
	}
}

func TestSessionRefreshesAndOrganizationsUsesDPoP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(TokenResponse{AccessToken: "fresh-access", RefreshToken: "fresh-refresh", TokenType: "DPoP", ExpiresIn: 300, SessionID: "fresh-session"})
	})
	mux.HandleFunc("GET /api/identity/organizations/v1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "DPoP fresh-access" || r.Header.Get("DPoP") == "" {
			t.Errorf("unexpected auth headers: %v", r.Header)
		}
		_, _ = w.Write([]byte(`{"data":[{"slug":"authenticity-labs"}]}`))
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	originalHTTPClient := defaultHTTPClient
	defaultHTTPClient = server.Client()
	defer func() { defaultHTTPClient = originalHTTPClient }()
	key, err := NewDPoPKey()
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := key.Encode()
	store := Store{Root: t.TempDir()}
	if err := store.Save(Credentials{Registry: server.URL, ClientID: ClientID, AccessToken: "expired", RefreshToken: "refresh", ExpiresAt: time.Now().Add(-time.Minute), PrivateKey: encoded}); err != nil {
		t.Fatal(err)
	}
	payload, err := Organizations(context.Background(), server.URL, store)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "authenticity-labs") {
		t.Fatalf("payload=%s", payload)
	}
}

func TestDPoPProofOmitsQueryFromHTU(t *testing.T) {
	key, err := NewDPoPKey()
	if err != nil {
		t.Fatal(err)
	}
	proof, err := key.Proof(http.MethodGet, "https://example.test/path?secret=value", "access")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(proof, ".")
	if len(parts) != 3 {
		t.Fatalf("invalid proof %q", proof)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(decoded), "secret") || !strings.Contains(string(decoded), `"htu":"https://example.test/path"`) {
		t.Fatalf("claims=%s", decoded)
	}
}
