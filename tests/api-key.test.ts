import test from 'node:test';
import assert from 'node:assert/strict';
import {
  computeApiKeyStatus,
  generateApiKeyPair,
  hashApiKeySecret,
  hasApiKeyScope,
  normalizeApiKeyScopes,
  parseApiKeyCredentials,
  verifyApiKeySecret,
} from '../src/utils/api-key';

test('generateApiKeyPair produces ak_/sk_ prefixes and verifies hash', () => {
  const { accessKey, secretKey } = generateApiKeyPair();
  assert.match(accessKey, /^ak_[0-9a-f]{32}$/);
  assert.match(secretKey, /^sk_[0-9a-f]{64}$/);

  const hash = hashApiKeySecret(secretKey);
  assert.equal(verifyApiKeySecret(secretKey, hash), true);
  assert.equal(verifyApiKeySecret(`${secretKey}x`, hash), false);
});

test('parseApiKeyCredentials supports HTTP Basic Auth and custom headers', () => {
  const basic = Buffer.from('ak_123:sk_456').toString('base64');
  assert.deepEqual(parseApiKeyCredentials({ authorization: `Basic ${basic}` }), {
    accessKey: 'ak_123',
    secretKey: 'sk_456',
  });

  assert.deepEqual(
    parseApiKeyCredentials({
      'x-access-key': 'ak_hdr',
      'x-secret-key': 'sk_hdr',
    }),
    { accessKey: 'ak_hdr', secretKey: 'sk_hdr' }
  );

  assert.equal(parseApiKeyCredentials({}), null);
});

test('normalizeApiKeyScopes and hasApiKeyScope enforce valid scopes and write->read implication', () => {
  assert.deepEqual(normalizeApiKeyScopes(['albums:write', 'albums:read', 'albums:write']), {
    scopes: ['albums:read', 'albums:write'],
  });
  assert.ok('error' in normalizeApiKeyScopes([]));
  assert.ok('error' in normalizeApiKeyScopes(['invalid:scope']));

  assert.equal(hasApiKeyScope('albums:write', 'albums:read'), true);
  assert.equal(hasApiKeyScope('albums:write', 'albums:delete'), false);
  assert.equal(hasApiKeyScope('albums:delete', 'albums:delete'), true);
});

test('computeApiKeyStatus distinguishes active, expired, and revoked keys', () => {
  const now = new Date('2026-06-01T00:00:00Z');
  assert.equal(computeApiKeyStatus({ revokedAt: null, expiresAt: null }, now), 'active');
  assert.equal(
    computeApiKeyStatus({ revokedAt: null, expiresAt: new Date('2026-05-01T00:00:00Z') }, now),
    'expired'
  );
  assert.equal(
    computeApiKeyStatus({ revokedAt: new Date('2026-05-01T00:00:00Z'), expiresAt: null }, now),
    'revoked'
  );
});
