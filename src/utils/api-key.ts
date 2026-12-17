import crypto from 'crypto';
import type { Request } from 'express';
import type {
  ApiKeyItem,
  ApiKeyModel,
  ApiKeyScope,
  ApiKeyStatus,
} from '$typings/api-keys';

export const VALID_API_KEY_SCOPES: readonly ApiKeyScope[] = [
  'albums:read',
  'albums:write',
  'albums:delete',
];

const VALID_SCOPE_SET = new Set<string>(VALID_API_KEY_SCOPES);

export function generateApiKeyPair(): { accessKey: string; secretKey: string } {
  const accessKey = `ak_${crypto.randomBytes(16).toString('hex')}`;
  const secretKey = `sk_${crypto.randomBytes(32).toString('hex')}`;
  return { accessKey, secretKey };
}

export function hashApiKeySecret(secret: string): string {
  return crypto.createHash('sha256').update(secret).digest('hex');
}

export function verifyApiKeySecret(
  plainSecret: string,
  expectedHash: string
): boolean {
  const actual = hashApiKeySecret(plainSecret);
  const a = Buffer.from(actual, 'utf8');
  const b = Buffer.from(expectedHash, 'utf8');
  if (a.length !== b.length) return false;
  return crypto.timingSafeEqual(a, b);
}

export function normalizeApiKeyScopes(
  rawScopes: unknown
): { scopes: ApiKeyScope[] } | { error: string } {
  if (!Array.isArray(rawScopes) || rawScopes.length === 0) {
    return { error: 'At least one scope is required' };
  }

  const seen = new Set<ApiKeyScope>();
  const out: ApiKeyScope[] = [];

  for (const item of rawScopes) {
    if (typeof item !== 'string') {
      return { error: 'Invalid scope value' };
    }
    const trimmed = item.trim();
    if (!VALID_SCOPE_SET.has(trimmed)) {
      return { error: `Unsupported scope: ${trimmed}` };
    }
    const scope = trimmed as ApiKeyScope;
    if (!seen.has(scope)) {
      seen.add(scope);
      out.push(scope);
    }
  }

  out.sort();
  return { scopes: out };
}

export function hasApiKeyScope(
  grantedRaw: string,
  required: ApiKeyScope
): boolean {
  const granted = grantedRaw.split(/\s+/).filter(Boolean);
  for (const sc of granted) {
    if (sc === required) return true;
    if (required === 'albums:read' && sc === 'albums:write') {
      return true;
    }
  }
  return false;
}

export function computeApiKeyStatus(
  key: Pick<ApiKeyModel, 'revokedAt' | 'expiresAt'>,
  now: Date = new Date()
): ApiKeyStatus {
  if (key.revokedAt) return 'revoked';
  if (key.expiresAt && new Date(key.expiresAt).getTime() < now.getTime()) {
    return 'expired';
  }
  return 'active';
}

export function formatApiKeyItem(
  key: ApiKeyModel,
  plainSecret?: string,
  now: Date = new Date()
): ApiKeyItem {
  return {
    id: key.id,
    name: key.name,
    access_key: key.accessKey,
    ...(plainSecret ? { secret_key: plainSecret } : {}),
    scopes: key.scopes.split(/\s+/).filter(Boolean) as ApiKeyScope[],
    status: computeApiKeyStatus(key, now),
    expires_at: key.expiresAt ? new Date(key.expiresAt).toISOString() : null,
    last_used_at: key.lastUsedAt ? new Date(key.lastUsedAt).toISOString() : null,
    revoked_at: key.revokedAt ? new Date(key.revokedAt).toISOString() : null,
    created_at: key.createdAt
      ? new Date(key.createdAt).toISOString()
      : now.toISOString(),
  };
}

export function parseApiKeyCredentials(
  headers: Pick<Request, 'headers'>['headers']
): { accessKey: string; secretKey: string } | null {
  const authHeader = headers.authorization;
  if (typeof authHeader === 'string' && authHeader.startsWith('Basic ')) {
    const encoded = authHeader.slice(6).trim();
    if (encoded) {
      const decoded = Buffer.from(encoded, 'base64').toString('utf8');
      const sepIdx = decoded.indexOf(':');
      if (sepIdx > 0) {
        const accessKey = decoded.slice(0, sepIdx).trim();
        const secretKey = decoded.slice(sepIdx + 1).trim();
        if (accessKey && secretKey) {
          return { accessKey, secretKey };
        }
      }
    }
  }

  const akHeader = headers['x-access-key'];
  const skHeader = headers['x-secret-key'];
  if (typeof akHeader === 'string' && typeof skHeader === 'string') {
    const accessKey = akHeader.trim();
    const secretKey = skHeader.trim();
    if (accessKey && secretKey) {
      return { accessKey, secretKey };
    }
  }

  return null;
}
