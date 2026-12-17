import { Router } from 'express';
import { StatusCodes } from 'http-status-codes';
import { getSessionCookieKey } from '$middlewares/session-cookie';
import { brandoLogger } from '$logger';
import { wrapRes } from '$utils';
import {
  createPkceChallenge,
  exchangeCodeForUser,
  getOidcConfig,
  getOidcDiscovery,
  isSecureRequest,
  OIDC_STATE_COOKIE_KEY,
  OidcStatePayload,
  randomBase64Url,
  sanitizeRedirectTo,
  SESSION_MAX_AGE_SECONDS,
  SessionPayload,
  signPayload,
  STATE_MAX_AGE_SECONDS,
  timingSafeStringEqual,
  verifyPayload,
} from '$utils/oidc';

export const authRouter = Router({ mergeParams: true });

authRouter.get('/login', async (req, res) => {
  try {
    const cfg = getOidcConfig();
    const discovery = await getOidcDiscovery(cfg.issuer);

    const state = randomBase64Url(32);
    const codeVerifier = randomBase64Url(32);
    const codeChallenge = createPkceChallenge(codeVerifier);
    const redirectTo = sanitizeRedirectTo(req.query.redirect_to);

    const stateCookie = signPayload<OidcStatePayload>(
      {
        state,
        codeVerifier,
        redirectTo,
        exp: Math.floor(Date.now() / 1000) + STATE_MAX_AGE_SECONDS,
      },
      cfg.sessionSecret
    );

    res.cookie(OIDC_STATE_COOKIE_KEY, stateCookie, {
      httpOnly: true,
      sameSite: 'lax',
      secure: isSecureRequest(req),
      path: '/',
      maxAge: STATE_MAX_AGE_SECONDS * 1000,
    });

    const authorizeUrl = new URL(discovery.authorization_endpoint);
    authorizeUrl.searchParams.set('response_type', 'code');
    authorizeUrl.searchParams.set('client_id', cfg.clientId);
    authorizeUrl.searchParams.set('redirect_uri', cfg.redirectUri);
    authorizeUrl.searchParams.set('scope', 'openid profile email');
    authorizeUrl.searchParams.set('state', state);
    authorizeUrl.searchParams.set('code_challenge', codeChallenge);
    authorizeUrl.searchParams.set('code_challenge_method', 'S256');

    res.redirect(StatusCodes.MOVED_TEMPORARILY, authorizeUrl.toString());
  } catch (e) {
    brandoLogger.error(`[auth] login init failed: ${e instanceof Error ? e.stack || e.message : String(e)}`);
    res.status(StatusCodes.INTERNAL_SERVER_ERROR).send('OIDC login initialization failed');
  }
});

authRouter.get('/callback', async (req, res) => {
  const secure = isSecureRequest(req);
  res.clearCookie(OIDC_STATE_COOKIE_KEY, {
    httpOnly: true,
    sameSite: 'lax',
    secure,
    path: '/',
  });

  try {
    const cfg = getOidcConfig();
    const error = typeof req.query.error === 'string' ? req.query.error : '';
    const code = typeof req.query.code === 'string' ? req.query.code : '';
    const state = typeof req.query.state === 'string' ? req.query.state : '';

    if (error || !code || !state) {
      brandoLogger.warn(`[auth] callback missing code/state or returned error: ${error || 'missing_params'}`);
      res.status(StatusCodes.BAD_REQUEST).send('Invalid OIDC callback parameters');
      return;
    }

    const stored = verifyPayload<OidcStatePayload>(
      req.cookies?.[OIDC_STATE_COOKIE_KEY],
      cfg.sessionSecret
    );
    if (!stored || !timingSafeStringEqual(stored.state, state)) {
      brandoLogger.warn('[auth] callback state mismatch or expired');
      res.status(StatusCodes.BAD_REQUEST).send('Invalid or expired OIDC state');
      return;
    }

    const user = await exchangeCodeForUser(cfg, code, stored.codeVerifier);
    const sessionToken = signPayload<SessionPayload>(
      {
        user,
        exp: Math.floor(Date.now() / 1000) + SESSION_MAX_AGE_SECONDS,
      },
      cfg.sessionSecret
    );

    res.cookie(getSessionCookieKey(), sessionToken, {
      httpOnly: true,
      sameSite: 'lax',
      secure,
      path: '/',
      maxAge: SESSION_MAX_AGE_SECONDS * 1000,
    });

    res.redirect(StatusCodes.MOVED_TEMPORARILY, sanitizeRedirectTo(stored.redirectTo));
  } catch (e) {
    brandoLogger.error(`[auth] callback failed: ${e instanceof Error ? e.stack || e.message : String(e)}`);
    res.status(StatusCodes.BAD_GATEWAY).send('OIDC authentication failed');
  }
});

authRouter.post('/logout', (req, res) => {
  res.clearCookie(getSessionCookieKey(), {
    httpOnly: true,
    sameSite: 'lax',
    secure: isSecureRequest(req),
    path: '/',
  });
  res.send(wrapRes({}));
});
