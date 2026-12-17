import crypto from 'crypto';
import type { Request } from 'express';
import type { User } from '$typings/user';

export const OIDC_STATE_COOKIE_KEY = 'brando_oidc_state';
export const SESSION_MAX_AGE_SECONDS = 60 * 60 * 24 * 15;
export const STATE_MAX_AGE_SECONDS = 60 * 5;

export interface OidcDiscovery {
  issuer: string;
  authorization_endpoint: string;
  token_endpoint: string;
  userinfo_endpoint: string;
}

export interface OidcStatePayload {
  state: string;
  codeVerifier: string;
  redirectTo: string;
  exp: number;
}

export interface SessionPayload {
  user: User;
  exp: number;
}

interface OidcConfig {
  issuer: string;
  clientId: string;
  clientSecret: string;
  redirectUri: string;
  sessionSecret: string;
}

const requireEnv = (name: string): string => {
  const val = process.env[name]?.trim();
  if (!val) {
    throw new Error(`Missing required environment variable: ${name}`);
  }
  return val;
};

export const getOidcConfig = (): OidcConfig => ({
  issuer: requireEnv('OIDC_ISSUER').replace(/\/+$/, ''),
  clientId: requireEnv('OIDC_CLIENT_ID'),
  clientSecret: requireEnv('OIDC_CLIENT_SECRET'),
  redirectUri: requireEnv('OIDC_REDIRECT_URI'),
  sessionSecret: requireEnv('SESSION_SECRET'),
});

let cachedDiscovery: { issuer: string; promise: Promise<OidcDiscovery> } | null = null;

export const getOidcDiscovery = async (issuer: string): Promise<OidcDiscovery> => {
  const normalized = issuer.replace(/\/+$/, '');
  if (cachedDiscovery && cachedDiscovery.issuer === normalized) {
    return cachedDiscovery.promise;
  }

  const promise = (async () => {
    const res = await fetch(`${normalized}/.well-known/openid-configuration`, {
      headers: { Accept: 'application/json' },
    });
    if (!res.ok) {
      throw new Error(`OIDC discovery failed with status ${res.status}`);
    }
    const doc = (await res.json()) as Partial<OidcDiscovery>;
    if (!doc.authorization_endpoint || !doc.token_endpoint || !doc.userinfo_endpoint) {
      throw new Error('OIDC discovery document missing required endpoints');
    }
    return {
      issuer: doc.issuer || normalized,
      authorization_endpoint: doc.authorization_endpoint,
      token_endpoint: doc.token_endpoint,
      userinfo_endpoint: doc.userinfo_endpoint,
    };
  })().catch((err) => {
    if (cachedDiscovery?.issuer === normalized) {
      cachedDiscovery = null;
    }
    throw err;
  });

  cachedDiscovery = { issuer: normalized, promise };
  return promise;
};

export const randomBase64Url = (bytes = 32): string =>
  crypto.randomBytes(bytes).toString('base64url');

export const createPkceChallenge = (verifier: string): string =>
  crypto.createHash('sha256').update(verifier).digest('base64url');

const signString = (data: string, secret: string): string =>
  crypto.createHmac('sha256', secret).update(data).digest('base64url');

export const signPayload = <T extends { exp: number }>(
  payload: T,
  secret: string
): string => {
  const body = Buffer.from(JSON.stringify(payload), 'utf8').toString('base64url');
  const sig = signString(body, secret);
  return `${body}.${sig}`;
};

export const verifyPayload = <T extends { exp: number }>(
  token: string | undefined,
  secret: string,
  nowMs = Date.now()
): T | null => {
  if (!token) return null;
  const dot = token.indexOf('.');
  if (dot <= 0 || dot !== token.lastIndexOf('.')) return null;

  const body = token.slice(0, dot);
  const sig = token.slice(dot + 1);
  const expected = signString(body, secret);

  const sigBuf = Buffer.from(sig, 'utf8');
  const expectedBuf = Buffer.from(expected, 'utf8');
  if (sigBuf.length !== expectedBuf.length || !crypto.timingSafeEqual(sigBuf, expectedBuf)) {
    return null;
  }

  try {
    const parsed = JSON.parse(Buffer.from(body, 'base64url').toString('utf8')) as T;
    if (typeof parsed?.exp !== 'number' || parsed.exp <= Math.floor(nowMs / 1000)) {
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
};

export const timingSafeStringEqual = (a: string, b: string): boolean => {
  const bufA = Buffer.from(a, 'utf8');
  const bufB = Buffer.from(b, 'utf8');
  return bufA.length === bufB.length && crypto.timingSafeEqual(bufA, bufB);
};

export const sanitizeRedirectTo = (raw: unknown): string => {
  if (typeof raw !== 'string') return '/';
  const trimmed = raw.trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.includes('\\')) {
    return '/';
  }
  return trimmed;
};

export const isSecureRequest = (req: Request): boolean => {
  if (process.env.NODE_ENV === 'production') return true;
  if (req.secure) return true;
  const proto = req.get('x-forwarded-proto');
  return typeof proto === 'string' && proto.split(',')[0].trim() === 'https';
};

export const exchangeCodeForUser = async (
  cfg: OidcConfig,
  code: string,
  codeVerifier: string
): Promise<User> => {
  const discovery = await getOidcDiscovery(cfg.issuer);

  const tokenBody = new URLSearchParams({
    grant_type: 'authorization_code',
    code,
    redirect_uri: cfg.redirectUri,
    client_id: cfg.clientId,
    client_secret: cfg.clientSecret,
    code_verifier: codeVerifier,
  });

  const tokenRes = await fetch(discovery.token_endpoint, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/x-www-form-urlencoded',
      Accept: 'application/json',
    },
    body: tokenBody.toString(),
  });
  if (!tokenRes.ok) {
    const text = await tokenRes.text().catch(() => '');
    throw new Error(`OIDC token exchange failed (${tokenRes.status}): ${text}`);
  }

  const tokenData = (await tokenRes.json()) as { access_token?: string };
  if (!tokenData.access_token) {
    throw new Error('OIDC token response missing access_token');
  }

  const userRes = await fetch(discovery.userinfo_endpoint, {
    headers: {
      Authorization: `Bearer ${tokenData.access_token}`,
      Accept: 'application/json',
    },
  });
  if (!userRes.ok) {
    const text = await userRes.text().catch(() => '');
    throw new Error(`OIDC userinfo request failed (${userRes.status}): ${text}`);
  }

  const info = (await userRes.json()) as {
    sub?: string;
    preferred_username?: string;
    name?: string;
    nickname?: string;
    picture?: string | null;
  };
  if (!info.sub) {
    throw new Error('OIDC userinfo missing sub');
  }

  const parsedId = Number(info.sub);
  return {
    id: Number.isFinite(parsedId) ? parsedId : 0,
    username: info.preferred_username || info.name || info.sub,
    nickname: info.nickname || info.name || info.preferred_username || info.sub,
    faceUrl: info.picture || '',
    selfInfo: '',
  };
};
