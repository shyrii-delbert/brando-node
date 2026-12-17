package handler

import (
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/errx"
)

func (s *Server) oidcConfig() auth.OIDCConfig {
	return auth.OIDCConfig{
		Issuer:        s.Cfg.OIDCIssuer,
		ClientID:      s.Cfg.OIDCClientID,
		ClientSecret:  s.Cfg.OIDCClientSecret,
		RedirectURI:   s.Cfg.OIDCRedirectURI,
		SessionSecret: s.Cfg.SessionSecret,
	}
}

func (s *Server) handleAuthLogin(c *gin.Context) {
	cfg := s.oidcConfig()
	if err := cfg.Validate(); err != nil {
		slog.Error("[auth] login init failed", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}

	discovery, err := s.OIDC.Discover(c.Request.Context(), cfg.Issuer)
	if err != nil {
		slog.Error("[auth] discovery failed", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}

	state, err := auth.RandomBase64URL(32)
	if err != nil {
		slog.Error("[auth] random state failed", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}
	codeVerifier, err := auth.RandomBase64URL(32)
	if err != nil {
		slog.Error("[auth] random verifier failed", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}
	codeChallenge := auth.CreatePKCEChallenge(codeVerifier)
	redirectTo := auth.SanitizeRedirectTo(c.Query("redirect_to"))

	stateCookie, err := auth.SignPayload(auth.OIDCStatePayload{
		State:        state,
		CodeVerifier: codeVerifier,
		RedirectTo:   redirectTo,
		Exp:          time.Now().Unix() + auth.StateMaxAgeSeconds,
	}, cfg.SessionSecret)
	if err != nil {
		slog.Error("[auth] sign state cookie failed", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}

	setCookie(c, auth.OIDCStateCookieKey, stateCookie, auth.StateMaxAgeSeconds, s.isSecureRequest(c))

	authURL, err := url.Parse(discovery.AuthorizationEndpoint)
	if err != nil {
		slog.Error("[auth] invalid authorization_endpoint", "err", err)
		c.String(http.StatusInternalServerError, "OIDC login initialization failed")
		return
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURI)
	q.Set("scope", "openid profile email")
	q.Set("state", state)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	authURL.RawQuery = q.Encode()

	c.Redirect(http.StatusFound, authURL.String())
}

func (s *Server) handleAuthCallback(c *gin.Context) {
	secure := s.isSecureRequest(c)
	clearCookie(c, auth.OIDCStateCookieKey, secure)

	cfg := s.oidcConfig()
	if err := cfg.Validate(); err != nil {
		slog.Error("[auth] callback config invalid", "err", err)
		c.String(http.StatusBadGateway, "OIDC authentication failed")
		return
	}

	errParam := c.Query("error")
	code := c.Query("code")
	state := c.Query("state")
	if errParam != "" || code == "" || state == "" {
		slog.Warn("[auth] callback missing code/state or returned error", "error", errParam)
		c.String(http.StatusBadRequest, "Invalid OIDC callback parameters")
		return
	}

	stateCookie, _ := c.Cookie(auth.OIDCStateCookieKey)
	stored, ok := auth.VerifyPayload[auth.OIDCStatePayload](stateCookie, cfg.SessionSecret, time.Now())
	if !ok || stored == nil || !auth.TimingSafeEqual(stored.State, state) {
		slog.Warn("[auth] callback state mismatch or expired")
		c.String(http.StatusBadRequest, "Invalid or expired OIDC state")
		return
	}

	user, err := s.OIDC.ExchangeCodeForUser(c.Request.Context(), cfg, code, stored.CodeVerifier)
	if err != nil {
		slog.Error("[auth] callback token/userinfo failed", "err", err)
		c.String(http.StatusBadGateway, "OIDC authentication failed")
		return
	}

	sessionToken, err := auth.SignPayload(auth.SessionPayload{
		User: user,
		Exp:  time.Now().Unix() + auth.SessionMaxAgeSeconds,
	}, cfg.SessionSecret)
	if err != nil {
		slog.Error("[auth] sign session token failed", "err", err)
		c.String(http.StatusBadGateway, "OIDC authentication failed")
		return
	}

	setCookie(c, s.Cfg.SessionCookieKey, sessionToken, auth.SessionMaxAgeSeconds, secure)
	c.Redirect(http.StatusFound, auth.SanitizeRedirectTo(stored.RedirectTo))
}

func (s *Server) handleAuthLogout(c *gin.Context) {
	clearCookie(c, s.Cfg.SessionCookieKey, s.isSecureRequest(c))
	errx.OK(c, gin.H{})
}

func (s *Server) handleGetUser(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		errx.Fail(c, errx.ErrNotLogin)
		return
	}
	errx.OK(c, gin.H{"user": user})
}

func setCookie(c *gin.Context, name, value string, maxAge int, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearCookie(c *gin.Context, name string, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
