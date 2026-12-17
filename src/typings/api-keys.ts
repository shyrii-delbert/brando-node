export type ApiKeyScope = 'albums:read' | 'albums:write' | 'albums:delete';

export type ApiKeyStatus = 'active' | 'expired' | 'revoked';

export interface ApiKeyModel {
  id: string;
  userId: number;
  name: string;
  accessKey: string;
  secretHash: string;
  scopes: string;
  expiresAt?: Date | null;
  lastUsedAt?: Date | null;
  revokedAt?: Date | null;
  createdAt?: Date;
  updatedAt?: Date;
}

export interface ApiKeyItem {
  id: string;
  name: string;
  access_key: string;
  secret_key?: string;
  scopes: ApiKeyScope[];
  status: ApiKeyStatus;
  expires_at: string | null;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

export interface CreateApiKeyReq {
  name?: string;
  scopes?: string[];
  expires_in_days?: number;
}
