package tools

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

const (
	oauthClientCredential = "oauth_client"
	oauthTokensCredential = "oauth_tokens"
	oauthPendingTTL       = 10 * time.Minute
	oauthRefreshSkew      = 30 * time.Second
	oauthClientPath       = "/api/oauth/client.json"
	oauthCallbackPath     = "/api/tools/oauth/callback"
	oauthSettingsPath     = "/settings/tools"
)

type oauthClient struct {
	ID     string `json:"id"`
	Secret string `json:"secret,omitempty"`
}

type oauthTokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
	TokenURL     string    `json:"token_url"`
	Resource     string    `json:"resource"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret,omitempty"`
	AuthStyle    string    `json:"auth_style,omitempty"`
	Issuer       string    `json:"issuer,omitempty"`
}

type oauthPending struct {
	Server       string
	Verifier     string
	ClientID     string
	ClientSecret string
	AuthStyle    string
	TokenURL     string
	Resource     string
	Issuer       string
	RedirectURI  string
	Expiry       time.Time
}

type oauthDiscovery struct {
	Resource string
	PRM      *oauthex.ProtectedResourceMetadata
	AS       *oauthex.AuthServerMeta
}

// ClientMetadata is Donna's OAuth Client ID Metadata Document.
type ClientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// ClientMetadataDocument returns the public client metadata document.
func (c *Catalogue) ClientMetadataDocument() (ClientMetadata, error) {
	base, err := c.publicURL()
	if err != nil {
		return ClientMetadata{}, err
	}

	return ClientMetadata{
		ClientID:                base + oauthClientPath,
		ClientName:              "Donna",
		RedirectURIs:            []string{base + oauthCallbackPath},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	}, nil
}

// StartOAuth begins authorization for a stored OAuth server and returns the URL to open.
func (c *Catalogue) StartOAuth(ctx context.Context, name string) (string, error) {
	if c.opt.Store == nil {
		return "", fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	rec, ok, err := c.opt.Store.Get(ctx, name)
	if err != nil {
		return "", err
	}

	if !ok {
		return "", fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if rec.Auth != "oauth" {
		return "", fmt.Errorf("%w: server %s does not use oauth", ErrInvalid, name)
	}

	base, err := c.publicURL()
	if err != nil {
		return "", err
	}

	disc, err := c.discoverOAuth(ctx, rec.URL, nil)
	if err != nil {
		return "", err
	}

	client, style, err := c.resolveOAuthClient(ctx, rec.Name, disc.AS, base)
	if err != nil {
		return "", err
	}

	verifier := oauth2.GenerateVerifier()

	state, err := randomState()
	if err != nil {
		return "", err
	}

	redirectURI := base + oauthCallbackPath
	cfg := oauth2Config(client, style, disc.AS, redirectURI, disc.scopes())

	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("resource", disc.Resource),
		oauth2.SetAuthURLParam("access_type", "offline"),
		oauth2.SetAuthURLParam("prompt", "consent"),
	}

	authURL := cfg.AuthCodeURL(state, opts...)

	c.oauthMu.Lock()
	c.oauthPending[state] = oauthPending{
		Server:       rec.Name,
		Verifier:     verifier,
		ClientID:     client.ID,
		ClientSecret: client.Secret,
		AuthStyle:    style,
		TokenURL:     disc.AS.TokenEndpoint,
		Resource:     disc.Resource,
		Issuer:       disc.AS.Issuer,
		RedirectURI:  redirectURI,
		Expiry:       time.Now().Add(oauthPendingTTL),
	}
	c.oauthMu.Unlock()

	return authURL, nil
}

// FinishOAuth exchanges the callback code, stores tokens and reloads the catalogue.
func (c *Catalogue) FinishOAuth(ctx context.Context, code, state, iss, authErr string) (string, error) {
	if strings.TrimSpace(authErr) != "" {
		return oauthSettingsPath, fmt.Errorf("%w: %s", ErrOAuth, authErr)
	}

	pending, ok := c.takePending(state)
	if !ok {
		return oauthSettingsPath, fmt.Errorf("%w: unknown or expired state", ErrOAuth)
	}

	if pending.Issuer != "" && iss != "" && strings.TrimRight(iss, "/") != strings.TrimRight(pending.Issuer, "/") {
		return oauthSettingsPath, fmt.Errorf("%w: issuer mismatch", ErrOAuth)
	}

	if strings.TrimSpace(code) == "" {
		return oauthSettingsPath, fmt.Errorf("%w: missing authorization code", ErrOAuth)
	}

	client := oauthClient{ID: pending.ClientID, Secret: pending.ClientSecret}
	cfg := oauth2Config(client, pending.AuthStyle, &oauthex.AuthServerMeta{
		TokenEndpoint: pending.TokenURL,
	}, pending.RedirectURI, nil)

	clientCtx := context.WithValue(ctx, oauth2.HTTPClient, c.httpClient())

	token, err := cfg.Exchange(clientCtx, code,
		oauth2.VerifierOption(pending.Verifier),
		oauth2.SetAuthURLParam("resource", pending.Resource),
	)
	if err != nil {
		return oauthSettingsPath, fmt.Errorf("%w: token exchange: %v", ErrOAuth, err)
	}

	if err := c.opt.Store.putOAuthClient(ctx, pending.Server, client); err != nil {
		return oauthSettingsPath, err
	}

	stored := tokensFromOAuth(token, pending)
	if strings.TrimSpace(stored.RefreshToken) == "" {
		prev, ok, err := c.opt.Store.OAuthTokens(ctx, pending.Server)
		if err != nil {
			return oauthSettingsPath, err
		}

		if ok && prev.ClientID == stored.ClientID && strings.TrimSpace(prev.RefreshToken) != "" {
			stored.RefreshToken = prev.RefreshToken
		}
	}

	if err := c.opt.Store.putOAuthTokens(ctx, pending.Server, stored); err != nil {
		return oauthSettingsPath, err
	}

	if err := c.Reload(ctx); err != nil {
		return oauthSettingsPath, err
	}

	return oauthSettingsPath, nil
}

func (c *Catalogue) oauthAccessToken(ctx context.Context, name string) (string, error) {
	if c.opt.Store == nil {
		return "", fmt.Errorf("oauth tokens are not stored")
	}

	tokens, ok, err := c.opt.Store.OAuthTokens(ctx, name)
	if err != nil {
		return "", err
	}

	if !ok || strings.TrimSpace(tokens.AccessToken) == "" {
		return "", fmt.Errorf("oauth authorization required")
	}

	if tokens.Expiry.IsZero() || time.Now().Before(tokens.Expiry.Add(-oauthRefreshSkew)) {
		return tokens.AccessToken, nil
	}

	refreshed, err := c.refreshOAuth(ctx, name, tokens)
	if err != nil {
		return "", err
	}

	return refreshed.AccessToken, nil
}

func (c *Catalogue) refreshOAuth(ctx context.Context, name string, tokens oauthTokens) (oauthTokens, error) {
	if strings.TrimSpace(tokens.RefreshToken) == "" {
		_ = c.opt.Store.deleteOAuthTokens(ctx, name)
		return oauthTokens{}, fmt.Errorf("oauth token revoked")
	}

	cfg := oauth2Config(oauthClient{ID: tokens.ClientID, Secret: tokens.ClientSecret}, tokens.AuthStyle, &oauthex.AuthServerMeta{
		TokenEndpoint: tokens.TokenURL,
	}, "", nil)
	src := cfg.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, c.httpClient()), &oauth2.Token{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		Expiry:       time.Now().Add(-time.Minute),
	})

	next, err := src.Token()
	if err != nil {
		if oauthRefreshRevoked(err) {
			_ = c.opt.Store.deleteOAuthTokens(ctx, name)
			return oauthTokens{}, fmt.Errorf("oauth token revoked")
		}

		return oauthTokens{}, fmt.Errorf("oauth token refresh: %w", err)
	}

	updated := tokens

	updated.AccessToken = next.AccessToken
	if next.RefreshToken != "" {
		updated.RefreshToken = next.RefreshToken
	}

	updated.Expiry = next.Expiry
	if err := c.opt.Store.putOAuthTokens(ctx, name, updated); err != nil {
		return oauthTokens{}, err
	}

	return updated, nil
}

func (c *Catalogue) resolveOAuthClient(ctx context.Context, server string, asm *oauthex.AuthServerMeta, publicURL string) (oauthClient, string, error) {
	stored, ok, err := c.opt.Store.OAuthClient(ctx, server)
	if err != nil {
		return oauthClient{}, "", err
	}

	if ok && strings.TrimSpace(stored.ID) != "" {
		return stored, authStyleName(asm.TokenEndpointAuthMethodsSupported, stored.Secret != ""), nil
	}

	if asm.ClientIDMetadataDocumentSupported && cimdURLAllowed(publicURL+oauthClientPath) {
		return oauthClient{ID: publicURL + oauthClientPath}, "none", nil
	}

	if strings.TrimSpace(asm.RegistrationEndpoint) != "" {
		meta := &oauthex.ClientRegistrationMetadata{
			RedirectURIs:            []string{publicURL + oauthCallbackPath},
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"authorization_code", "refresh_token"},
			ResponseTypes:           []string{"code"},
			ClientName:              "Donna",
			ApplicationType:         "web",
		}

		reg, err := oauthex.RegisterClient(ctx, asm.RegistrationEndpoint, meta, c.httpClient())
		if err == nil && strings.TrimSpace(reg.ClientID) != "" {
			client := oauthClient{ID: reg.ClientID, Secret: reg.ClientSecret}
			if err := c.opt.Store.putOAuthClient(ctx, server, client); err != nil {
				return oauthClient{}, "", err
			}

			style := "none"
			if client.Secret != "" {
				style = authStyleName(asm.TokenEndpointAuthMethodsSupported, true)
			}

			return client, style, nil
		}
	}

	return oauthClient{}, "", fmt.Errorf("%w: enter a client ID and secret for this server", ErrOAuthClient)
}

func (c *Catalogue) discoverOAuth(ctx context.Context, rawURL string, www []string) (oauthDiscovery, error) {
	httpClient := c.httpClient()

	var challenges []oauthex.Challenge

	if len(www) > 0 {
		parsed, err := oauthex.ParseWWWAuthenticate(www)
		if err == nil {
			challenges = parsed
		}
	}

	prm, resource, err := fetchProtectedResource(ctx, httpClient, rawURL, challenges)
	if err != nil {
		return oauthDiscovery{}, err
	}

	if prm == nil || len(prm.AuthorizationServers) == 0 {
		return oauthDiscovery{}, fmt.Errorf("%w: protected resource metadata is missing", ErrOAuth)
	}

	asm, err := fetchAuthServerMeta(ctx, httpClient, prm.AuthorizationServers[0])
	if err != nil {
		return oauthDiscovery{}, err
	}

	if asm == nil {
		return oauthDiscovery{}, fmt.Errorf("%w: authorization server metadata is missing", ErrOAuth)
	}

	if !containsS256(asm.CodeChallengeMethodsSupported) {
		return oauthDiscovery{}, fmt.Errorf("%w: authorization server does not support PKCE S256", ErrOAuth)
	}

	return oauthDiscovery{Resource: resource, PRM: prm, AS: asm}, nil
}

func (d oauthDiscovery) scopes() []string {
	var scopes []string

	switch {
	case d.PRM != nil && len(d.PRM.ScopesSupported) > 0:
		scopes = append(scopes, d.PRM.ScopesSupported...)
	case d.AS != nil:
		scopes = append(scopes, d.AS.ScopesSupported...)
	}

	if d.AS != nil && containsScope(d.AS.ScopesSupported, "offline_access") && !containsScope(scopes, "offline_access") {
		scopes = append(scopes, "offline_access")
	}

	return scopes
}

func fetchProtectedResource(ctx context.Context, httpClient *http.Client, resourceURL string, challenges []oauthex.Challenge) (*oauthex.ProtectedResourceMetadata, string, error) {
	for _, candidate := range protectedResourceMetadataURLs(resourceMetadataURL(challenges), resourceURL) {
		prm, err := oauthex.GetProtectedResourceMetadata(ctx, candidate.URL, candidate.Resource, httpClient)
		if err != nil || prm == nil {
			continue
		}

		return prm, prm.Resource, nil
	}

	return nil, "", fmt.Errorf("%w: protected resource metadata not found", ErrOAuth)
}

func fetchAuthServerMeta(ctx context.Context, httpClient *http.Client, issuer string) (*oauthex.AuthServerMeta, error) {
	for _, metadataURL := range authorizationServerMetadataURLs(issuer) {
		asm, err := oauthex.GetAuthServerMeta(ctx, metadataURL, issuer, httpClient)
		if err != nil || asm == nil {
			continue
		}

		if asm.AuthorizationEndpoint == "" || asm.TokenEndpoint == "" {
			continue
		}

		return asm, nil
	}

	return nil, fmt.Errorf("%w: authorization server metadata not found", ErrOAuth)
}

func looksLikeOAuth(ctx context.Context, httpClient *http.Client, resourceURL string, header http.Header) bool {
	challenges, err := oauthex.ParseWWWAuthenticate(header.Values("WWW-Authenticate"))
	if err != nil {
		challenges = nil
	}

	prm, _, err := fetchProtectedResource(ctx, httpClient, resourceURL, challenges)

	return err == nil && prm != nil && len(prm.AuthorizationServers) > 0
}

type prmCandidate struct {
	URL      string
	Resource string
}

func protectedResourceMetadataURLs(metadataURL, resourceURL string) []prmCandidate {
	var urls []prmCandidate
	if metadataURL != "" {
		urls = append(urls, prmCandidate{URL: metadataURL, Resource: resourceURL})
	}

	ru, err := url.Parse(resourceURL)
	if err != nil {
		return urls
	}

	mu := *ru
	mu.Path = "/.well-known/oauth-protected-resource/" + strings.TrimLeft(ru.Path, "/")
	urls = append(urls, prmCandidate{URL: mu.String(), Resource: resourceURL})

	mu.Path = "/.well-known/oauth-protected-resource"
	root := *ru
	root.Path = ""
	root.RawQuery = ""
	urls = append(urls, prmCandidate{URL: mu.String(), Resource: root.String()})

	return urls
}

func authorizationServerMetadataURLs(issuerURL string) []string {
	baseURL, err := url.Parse(issuerURL)
	if err != nil {
		return nil
	}

	issuerPath := strings.Trim(baseURL.Path, "/")
	if issuerPath == "" {
		baseURL.Path = "/.well-known/oauth-authorization-server"
		oauth := baseURL.String()
		baseURL.Path = "/.well-known/openid-configuration"

		return []string{oauth, baseURL.String()}
	}

	baseURL.Path = "/.well-known/oauth-authorization-server/" + issuerPath
	inserted := baseURL.String()
	baseURL.Path = "/.well-known/openid-configuration/" + issuerPath
	openidInserted := baseURL.String()
	baseURL.Path = "/" + issuerPath + "/.well-known/openid-configuration"

	return []string{inserted, openidInserted, baseURL.String()}
}

func resourceMetadataURL(challenges []oauthex.Challenge) string {
	var fallback string

	for _, c := range challenges {
		u := c.Params["resource_metadata"]
		if u == "" {
			continue
		}

		if strings.EqualFold(c.Scheme, "Bearer") {
			return u
		}

		if fallback == "" {
			fallback = u
		}
	}

	return fallback
}

func oauth2Config(client oauthClient, style string, asm *oauthex.AuthServerMeta, redirectURI string, scopes []string) *oauth2.Config {
	authStyle := oauth2.AuthStyleAutoDetect

	switch style {
	case "params", "none":
		authStyle = oauth2.AuthStyleInParams
	case "header":
		authStyle = oauth2.AuthStyleInHeader
	}

	return &oauth2.Config{
		ClientID:     client.ID,
		ClientSecret: client.Secret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   asm.AuthorizationEndpoint,
			TokenURL:  asm.TokenEndpoint,
			AuthStyle: authStyle,
		},
		RedirectURL: redirectURI,
		Scopes:      scopes,
	}
}

func tokensFromOAuth(token *oauth2.Token, pending oauthPending) oauthTokens {
	return oauthTokens{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		Expiry:       token.Expiry,
		TokenURL:     pending.TokenURL,
		Resource:     pending.Resource,
		ClientID:     pending.ClientID,
		ClientSecret: pending.ClientSecret,
		AuthStyle:    pending.AuthStyle,
		Issuer:       pending.Issuer,
	}
}

func (c *Catalogue) takePending(state string) (oauthPending, bool) {
	c.oauthMu.Lock()
	defer c.oauthMu.Unlock()

	pending, ok := c.oauthPending[state]
	if !ok {
		return oauthPending{}, false
	}

	delete(c.oauthPending, state)

	if time.Now().After(pending.Expiry) {
		return oauthPending{}, false
	}

	return pending, true
}

func (c *Catalogue) publicURL() (string, error) {
	base := strings.TrimRight(strings.TrimSpace(c.opt.PublicURL), "/")
	if base == "" {
		return "", fmt.Errorf("%w: server public URL is not configured", ErrInvalid)
	}

	return base, nil
}

func (c *Catalogue) httpClient() *http.Client {
	timeout := c.opt.CallTimeout
	if timeout <= 0 {
		timeout = defaultCallTimeout
	}

	return &http.Client{Timeout: timeout}
}

func randomState() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("oauth state: %w", err)
	}

	return hex.EncodeToString(buf[:]), nil
}

func oauthRefreshRevoked(err error) bool {
	var retrieve *oauth2.RetrieveError
	if !errors.As(err, &retrieve) {
		return false
	}

	switch retrieve.ErrorCode {
	case "invalid_grant", "invalid_token":
		return true
	default:
		return false
	}
}

func containsScope(scopes []string, want string) bool {
	for _, scope := range scopes {
		if scope == want {
			return true
		}
	}

	return false
}

func containsS256(methods []string) bool {
	if len(methods) == 0 {
		return true
	}

	for _, method := range methods {
		if strings.EqualFold(method, "S256") {
			return true
		}
	}

	return false
}

func cimdURLAllowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Path == "" || u.Path == "/" {
		return false
	}

	if u.Scheme == "https" {
		return true
	}

	host := u.Hostname()

	return u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost" || host == "::1")
}

func authStyleName(supported []string, confidential bool) string {
	if !confidential {
		return "none"
	}

	for _, method := range supported {
		if method == "client_secret_post" {
			return "params"
		}
	}

	return "header"
}

type oauthRoundTripper struct {
	cat    *Catalogue
	server string
	base   http.RoundTripper
}

func (o *oauthRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := snapshotBody(req)
	if err != nil {
		return nil, err
	}

	token, err := o.cat.oauthAccessToken(req.Context(), o.server)
	if err != nil {
		return nil, err
	}

	resp, err := o.roundTrip(req, body, token)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}

	_ = resp.Body.Close()

	tokens, ok, loadErr := o.cat.opt.Store.OAuthTokens(req.Context(), o.server)
	if loadErr != nil || !ok {
		return nil, fmt.Errorf("oauth authorization required")
	}

	refreshed, refreshErr := o.cat.refreshOAuth(req.Context(), o.server, tokens)
	if refreshErr != nil {
		return nil, refreshErr
	}

	return o.roundTrip(req, body, refreshed.AccessToken)
}

func (o *oauthRoundTripper) roundTrip(req *http.Request, body []byte, token string) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+token)

	if body != nil {
		clone.Body = io.NopCloser(bytes.NewReader(body))
		clone.ContentLength = int64(len(body))
		clone.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
	}

	base := o.base
	if base == nil {
		base = http.DefaultTransport
	}

	return base.RoundTrip(clone)
}

func snapshotBody(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		return nil, nil
	}

	body, err := io.ReadAll(req.Body)
	_ = req.Body.Close()

	if err != nil {
		return nil, err
	}

	req.Body = io.NopCloser(bytes.NewReader(body))

	return body, nil
}
