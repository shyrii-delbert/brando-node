const DEFAULT_SESSION_COOKIE_KEY = 'brando_session';

export const getSessionCookieKey = (): string =>
  process.env.SESSION_COOKIE_KEY || DEFAULT_SESSION_COOKIE_KEY;
