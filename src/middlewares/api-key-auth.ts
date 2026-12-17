import type { RequestHandler } from 'express';
import { ErrorType } from '$consts/errors';
import { ApiKey } from '$db/models/api-key';
import { brandoLogger } from '$logger';
import type { ApiKeyScope } from '$typings/api-keys';
import type { BrandoError } from '$typings/errors';
import {
  computeApiKeyStatus,
  hasApiKeyScope,
  parseApiKeyCredentials,
  verifyApiKeySecret,
} from '$utils/api-key';

export function requireApiKey(requiredScope: ApiKeyScope): RequestHandler {
  return async (req, _res, next) => {
    const creds = parseApiKeyCredentials(req.headers);
    if (!creds) {
      next({ type: ErrorType.InvalidApiKey } as BrandoError);
      return;
    }

    try {
      const record = await ApiKey.findOne({
        where: { accessKey: creds.accessKey },
      });
      if (!record) {
        next({ type: ErrorType.InvalidApiKey } as BrandoError);
        return;
      }

      const key = record.get();
      if (computeApiKeyStatus(key) !== 'active') {
        next({ type: ErrorType.InvalidApiKey } as BrandoError);
        return;
      }

      if (!verifyApiKeySecret(creds.secretKey, key.secretHash)) {
        next({ type: ErrorType.InvalidApiKey } as BrandoError);
        return;
      }

      if (!hasApiKeyScope(key.scopes, requiredScope)) {
        next({
          type: ErrorType.Forbidden,
          extraInfo: `Required scope: ${requiredScope}`,
        } as BrandoError);
        return;
      }

      req.userId = key.userId;

      // Update last_used_at asynchronously without blocking request latency
      record.update({ lastUsedAt: new Date() }).catch((err) => {
        brandoLogger.warn('[api-key-auth] failed to update lastUsedAt:', err);
      });

      next();
    } catch (err) {
      next({
        type: ErrorType.DBError,
        extraInfo: String(err),
      } as BrandoError);
    }
  };
}
