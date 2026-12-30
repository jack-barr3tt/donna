package testserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AuthServer is a fake OAuth authorization server for MCP tests.
type AuthServer struct {
	mu sync.Mutex

	CIMD               bool
	Dynamic            bool
	Clients            map[string]ClientReg
	AccessTTL          time.Duration
	ScopesSupported    []string
	omitRefresh        bool
	refreshUnavailable bool
	codes              map[string]authCode
	access             map[string]tokenRec
	refresh            map[string]tokenRec
	revoked            map[string]struct{}
	server             *httptest.Server
}

// AuthOptions configures StartAuth.
type AuthOptions struct {
	CIMD            bool
	Dynamic         bool
	Clients         map[string]ClientReg
	AccessTTL       time.Duration
	ScopesSupported []string
}

// ClientReg is a client the fake authorization server accepts.
type ClientReg struct {
	Secret       string
	RedirectURIs []string
}

type authCode struct {
	ClientID    string
	RedirectURI string
	Challenge   string
	Resource    string
	Expiry      time.Time
}

type tokenRec struct {
	ClientID string
	Expiry   time.Time
}

// StartAuth starts a fake authorization server. Close it with Close.
func StartAuth(opts AuthOptions) *AuthServer {
	s := &AuthServer{
		CIMD:            opts.CIMD,
		Dynamic:         opts.Dynamic,
		Clients:         opts.Clients,
		AccessTTL:       opts.AccessTTL,
		ScopesSupported: opts.ScopesSupported,
		codes:           make(map[string]authCode),
		access:          make(map[string]tokenRec),
		refresh:         make(map[string]tokenRec),
		revoked:         make(map[string]struct{}),
	}
	if s.Clients == nil {
		s.Clients = make(map[string]ClientReg)
	}

	if s.AccessTTL <= 0 {
		s.AccessTTL = time.Hour
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", s.metadata)
	mux.HandleFunc("/.well-known/openid-configuration", s.metadata)
	mux.HandleFunc("/authorize", s.authorize)
	mux.HandleFunc("/token", s.token)
	mux.HandleFunc("/register", s.register)
	s.server = httptest.NewServer(mux)

	return s
}

// URL is the issuer URL of the fake authorization server.
func (s *AuthServer) URL() string {
	return s.server.URL
}

// Close shuts down the fake authorization server.
func (s *AuthServer) Close() {
	s.server.Close()
}

// ValidAccess reports whether token is a live access token.
func (s *AuthServer) ValidAccess(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.access[token]

	return ok && time.Now().Before(rec.Expiry)
}

// RevokeRefresh invalidates every refresh token.
func (s *AuthServer) RevokeRefresh() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for token := range s.refresh {
		s.revoked[token] = struct{}{}
	}
}

// ExpireAccess marks every access token as expired.
func (s *AuthServer) ExpireAccess() {
	s.mu.Lock()
	defer s.mu.Unlock()

	past := time.Now().Add(-time.Minute)
	for token, rec := range s.access {
		rec.Expiry = past
		s.access[token] = rec
	}
}

// SetOmitRefresh controls whether the next authorization-code exchange omits a refresh token.
func (s *AuthServer) SetOmitRefresh(omit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.omitRefresh = omit
}

// SetRefreshUnavailable makes refresh-token requests fail with HTTP 503.
func (s *AuthServer) SetRefreshUnavailable(unavailable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refreshUnavailable = unavailable
}

func (s *AuthServer) metadata(w http.ResponseWriter, _ *http.Request) {
	body := map[string]any{
		"issuer":                                s.URL(),
		"authorization_endpoint":                s.URL() + "/authorize",
		"token_endpoint":                        s.URL() + "/token",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"client_id_metadata_document_supported": s.CIMD,
	}
	if len(s.ScopesSupported) > 0 {
		body["scopes_supported"] = s.ScopesSupported
	}

	if s.Dynamic {
		body["registration_endpoint"] = s.URL() + "/register"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func (s *AuthServer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")

	if !s.clientAllowed(clientID, redirectURI) {
		http.Error(w, "invalid client", http.StatusBadRequest)
		return
	}

	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "pkce required", http.StatusBadRequest)
		return
	}

	code := randomHex()

	s.mu.Lock()
	s.codes[code] = authCode{
		ClientID:    clientID,
		RedirectURI: redirectURI,
		Challenge:   q.Get("code_challenge"),
		Resource:    q.Get("resource"),
		Expiry:      time.Now().Add(5 * time.Minute),
	}
	s.mu.Unlock()

	next, err := url.Parse(redirectURI)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusBadRequest)
		return
	}

	vals := next.Query()
	vals.Set("code", code)
	vals.Set("state", q.Get("state"))
	vals.Set("iss", s.URL())
	next.RawQuery = vals.Encode()
	http.Redirect(w, r, next.String(), http.StatusFound)
}

func (s *AuthServer) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	switch r.Form.Get("grant_type") {
	case "authorization_code":
		s.exchangeCode(w, r)
	case "refresh_token":
		s.refreshToken(w, r)
	default:
		writeOAuthError(w, "unsupported_grant_type")
	}
}

func (s *AuthServer) exchangeCode(w http.ResponseWriter, r *http.Request) {
	code := r.Form.Get("code")

	s.mu.Lock()
	pending, ok := s.codes[code]

	if ok {
		delete(s.codes, code)
	}
	s.mu.Unlock()

	if !ok || time.Now().After(pending.Expiry) {
		writeOAuthError(w, "invalid_grant")
		return
	}

	if r.Form.Get("redirect_uri") != pending.RedirectURI || r.Form.Get("client_id") != pending.ClientID {
		writeOAuthError(w, "invalid_grant")
		return
	}

	if s256(r.Form.Get("code_verifier")) != pending.Challenge {
		writeOAuthError(w, "invalid_grant")
		return
	}

	if pending.Resource != "" && r.Form.Get("resource") != pending.Resource {
		writeOAuthError(w, "invalid_target")
		return
	}

	s.mu.Lock()
	omitRefresh := s.omitRefresh
	s.mu.Unlock()

	s.writeTokens(w, pending.ClientID, !omitRefresh)
}

func (s *AuthServer) refreshToken(w http.ResponseWriter, r *http.Request) {
	refresh := r.Form.Get("refresh_token")

	s.mu.Lock()
	unavailable := s.refreshUnavailable
	rec, ok := s.refresh[refresh]
	_, revoked := s.revoked[refresh]
	s.mu.Unlock()

	if unavailable {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "temporarily_unavailable"})

		return
	}

	if !ok || revoked {
		writeOAuthError(w, "invalid_grant")
		return
	}

	s.writeTokens(w, rec.ClientID, true)
}

func (s *AuthServer) writeTokens(w http.ResponseWriter, clientID string, withRefresh bool) {
	access := randomHex()
	expiry := time.Now().Add(s.AccessTTL)

	s.mu.Lock()
	s.access[access] = tokenRec{ClientID: clientID, Expiry: expiry}
	s.mu.Unlock()

	expiresIn := int(s.AccessTTL.Seconds())
	if expiresIn < 1 {
		expiresIn = 1
	}

	body := map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
	}

	if withRefresh {
		refresh := randomHex()

		s.mu.Lock()
		s.refresh[refresh] = tokenRec{ClientID: clientID, Expiry: time.Now().Add(24 * time.Hour)}
		s.mu.Unlock()

		body["refresh_token"] = refresh
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func (s *AuthServer) register(w http.ResponseWriter, r *http.Request) {
	if !s.Dynamic {
		http.Error(w, "registration disabled", http.StatusNotFound)
		return
	}

	var req struct {
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.RedirectURIs) == 0 {
		http.Error(w, "invalid client metadata", http.StatusBadRequest)
		return
	}

	id := "dyn-" + randomHex()

	s.mu.Lock()
	s.Clients[id] = ClientReg{RedirectURIs: req.RedirectURIs}
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"client_id":                  id,
		"redirect_uris":              req.RedirectURIs,
		"token_endpoint_auth_method": "none",
	})
}

func (s *AuthServer) clientAllowed(clientID, redirectURI string) bool {
	s.mu.Lock()
	reg, ok := s.Clients[clientID]
	s.mu.Unlock()

	if ok {
		for _, allowed := range reg.RedirectURIs {
			if allowed == redirectURI {
				return true
			}
		}

		return false
	}

	if s.CIMD && strings.HasPrefix(clientID, "http") {
		return redirectURI != ""
	}

	return false
}

// StartOAuthMCP starts an MCP server that requires OAuth. Close the returned server.
func StartOAuthMCP(inner http.Handler, auth *AuthServer) *httptest.Server {
	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)

	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srv.URL,
			"authorization_servers": []string{auth.URL()},
			"scopes_supported":      []string{"tools"},
		})
	})
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !auth.ValidAccess(got) {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, srv.URL))
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}

		inner.ServeHTTP(w, r)
	}))

	srv.Start()

	return srv
}

// StartOpenOAuthMCP starts an MCP server that publishes OAuth protected-resource
// metadata and answers MCP requests without credentials, matching servers that
// only require a token for tools/call. Close the returned server.
func StartOpenOAuthMCP(inner http.Handler, auth *AuthServer) *httptest.Server {
	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)

	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srv.URL,
			"authorization_servers": []string{auth.URL()},
		})
	})
	mux.Handle("/", inner)

	srv.Start()

	return srv
}

func writeOAuthError(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomHex() string {
	var buf [16]byte

	_, _ = rand.Read(buf[:])

	return hex.EncodeToString(buf[:])
}
