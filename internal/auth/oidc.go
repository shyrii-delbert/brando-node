package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OIDCDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

type OIDCConfig struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	SessionSecret string
}

func (c OIDCConfig) Validate() error {
	switch {
	case c.Issuer == "":
		return errors.New("missing required environment variable: OIDC_ISSUER")
	case c.ClientID == "":
		return errors.New("missing required environment variable: OIDC_CLIENT_ID")
	case c.ClientSecret == "":
		return errors.New("missing required environment variable: OIDC_CLIENT_SECRET")
	case c.RedirectURI == "":
		return errors.New("missing required environment variable: OIDC_REDIRECT_URI")
	case c.SessionSecret == "":
		return errors.New("missing required environment variable: SESSION_SECRET")
	}
	return nil
}

type OIDCClient struct {
	httpClient *http.Client

	mu             sync.RWMutex
	cachedIssuer   string
	cachedDocument *OIDCDiscovery
}

func NewOIDCClient(httpClient *http.Client) *OIDCClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &OIDCClient{httpClient: httpClient}
}

func (c *OIDCClient) Discover(ctx context.Context, issuer string) (*OIDCDiscovery, error) {
	normalized := strings.TrimRight(strings.TrimSpace(issuer), "/")

	c.mu.RLock()
	if c.cachedIssuer == normalized && c.cachedDocument != nil {
		doc := *c.cachedDocument
		c.mu.RUnlock()
		return &doc, nil
	}
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("OIDC discovery failed with status %d", res.StatusCode)
	}

	var doc OIDCDiscovery
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode OIDC discovery: %w", err)
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.UserinfoEndpoint == "" {
		return nil, errors.New("OIDC discovery document missing required endpoints")
	}
	if doc.Issuer == "" {
		doc.Issuer = normalized
	}

	c.mu.Lock()
	c.cachedIssuer = normalized
	docCopy := doc
	c.cachedDocument = &docCopy
	c.mu.Unlock()

	return &doc, nil
}

func (c *OIDCClient) ExchangeCodeForUser(ctx context.Context, cfg OIDCConfig, code, codeVerifier string) (User, error) {
	discovery, err := c.Discover(ctx, cfg.Issuer)
	if err != nil {
		return User{}, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", cfg.RedirectURI)
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)
	form.Set("code_verifier", codeVerifier)

	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, discovery.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return User{}, err
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")

	tokenRes, err := c.httpClient.Do(tokenReq)
	if err != nil {
		return User{}, err
	}
	defer tokenRes.Body.Close()

	tokenBody, _ := io.ReadAll(io.LimitReader(tokenRes.Body, 1<<20))
	if tokenRes.StatusCode < 200 || tokenRes.StatusCode >= 300 {
		return User{}, fmt.Errorf("OIDC token exchange failed (%d): %s", tokenRes.StatusCode, string(tokenBody))
	}

	var tokenData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(tokenBody, &tokenData); err != nil || tokenData.AccessToken == "" {
		return User{}, errors.New("OIDC token response missing access_token")
	}

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, discovery.UserinfoEndpoint, nil)
	if err != nil {
		return User{}, err
	}
	userReq.Header.Set("Authorization", "Bearer "+tokenData.AccessToken)
	userReq.Header.Set("Accept", "application/json")

	userRes, err := c.httpClient.Do(userReq)
	if err != nil {
		return User{}, err
	}
	defer userRes.Body.Close()

	userBody, _ := io.ReadAll(io.LimitReader(userRes.Body, 1<<20))
	if userRes.StatusCode < 200 || userRes.StatusCode >= 300 {
		return User{}, fmt.Errorf("OIDC userinfo request failed (%d): %s", userRes.StatusCode, string(userBody))
	}

	var info struct {
		Sub               string  `json:"sub"`
		PreferredUsername string  `json:"preferred_username"`
		Name              string  `json:"name"`
		Nickname          string  `json:"nickname"`
		Picture           *string `json:"picture"`
	}
	if err := json.Unmarshal(userBody, &info); err != nil || info.Sub == "" {
		return User{}, errors.New("OIDC userinfo missing sub")
	}

	parsedID, _ := strconv.Atoi(info.Sub)
	username := firstNonEmpty(info.PreferredUsername, info.Name, info.Sub)
	nickname := firstNonEmpty(info.Nickname, info.Name, info.PreferredUsername, info.Sub)
	faceURL := ""
	if info.Picture != nil {
		faceURL = *info.Picture
	}

	return User{
		ID:       parsedID,
		Username: username,
		Nickname: nickname,
		FaceURL:  faceURL,
		SelfInfo: "",
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
