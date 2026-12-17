import test from 'node:test';
import assert from 'node:assert/strict';
import {
  createPkceChallenge,
  sanitizeRedirectTo,
  signPayload,
  verifyPayload,
} from '../src/utils/oidc';

test('signPayload and verifyPayload round-trip valid payload and reject tampering or expiry', () => {
  const secret = 'test-secret-key-at-least-32-chars-long';
  const nowMs = 1_700_000_000_000;
  const token = signPayload({ user: { id: 1, username: 'u' }, exp: Math.floor(nowMs / 1000) + 60 }, secret);

  const verified = verifyPayload<{ user: { id: number; username: string }; exp: number }>(
    token,
    secret,
    nowMs
  );
  assert.deepEqual(verified?.user, { id: 1, username: 'u' });

  // Wrong secret
  assert.equal(verifyPayload(token, 'wrong-secret', nowMs), null);

  // Tampered signature
  const tampered = token.slice(0, -1) + (token.endsWith('a') ? 'b' : 'a');
  assert.equal(verifyPayload(tampered, secret, nowMs), null);

  // Expired
  assert.equal(verifyPayload(token, secret, nowMs + 61_000), null);
});

test('sanitizeRedirectTo only allows safe relative paths', () => {
  assert.equal(sanitizeRedirectTo('/albums?page=2'), '/albums?page=2');
  assert.equal(sanitizeRedirectTo('https://evil.example.com'), '/');
  assert.equal(sanitizeRedirectTo('//evil.example.com'), '/');
  assert.equal(sanitizeRedirectTo('/\\evil.example.com'), '/');
  assert.equal(sanitizeRedirectTo(undefined), '/');
});

test('createPkceChallenge produces RFC 7636 S256 digest', () => {
  // Known RFC 7636 Appendix B test vector
  const verifier = 'dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk';
  assert.equal(createPkceChallenge(verifier), 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM');
});
