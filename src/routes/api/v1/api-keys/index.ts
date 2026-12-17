import { Router } from 'express';
import { v4 } from 'uuid';
import { ErrorType } from '$consts/errors';
import { ApiKey } from '$db/models/api-key';
import type { ApiKeyItem, CreateApiKeyReq } from '$typings/api-keys';
import type { BrandoError } from '$typings/errors';
import type { Response } from '$typings/response';
import { wrapRes } from '$utils';
import {
  formatApiKeyItem,
  generateApiKeyPair,
  hashApiKeySecret,
  normalizeApiKeyScopes,
} from '$utils/api-key';

const apiKeysRouter = Router({ mergeParams: true });

apiKeysRouter.get<{}, Response<{ api_keys: ApiKeyItem[] }>>(
  '/',
  async (req, res, next) => {
    try {
      const userId = req.userId;
      if (!userId) {
        next({ type: ErrorType.NotLogin } as BrandoError);
        return;
      }

      const records = await ApiKey.findAll({
        where: { userId },
        order: [['createdAt', 'DESC']],
      });
      const now = new Date();
      const api_keys = records.map((r) =>
        formatApiKeyItem(r.get(), undefined, now)
      );
      res.send(wrapRes({ api_keys }));
    } catch (err) {
      next({
        type: ErrorType.DBError,
        extraInfo: String(err),
      } as BrandoError);
    }
  }
);

apiKeysRouter.post<{}, Response<{ api_key: ApiKeyItem }>, CreateApiKeyReq>(
  '/',
  async (req, res, next) => {
    try {
      const userId = req.userId;
      if (!userId) {
        next({ type: ErrorType.NotLogin } as BrandoError);
        return;
      }

      const rawName = typeof req.body?.name === 'string' ? req.body.name.trim() : '';
      if (
        rawName.length < 1 ||
        rawName.length > 64 ||
        /[\u0000-\u001F\u007F]/.test(rawName)
      ) {
        next({
          type: ErrorType.InvalidParams,
          extraInfo: 'name must be 1..64 printable characters',
        } as BrandoError);
        return;
      }

      const scopeResult = normalizeApiKeyScopes(req.body?.scopes);
      if ('error' in scopeResult) {
        next({
          type: ErrorType.InvalidParams,
          extraInfo: scopeResult.error,
        } as BrandoError);
        return;
      }

      const now = new Date();
      let expiresAt: Date | null = null;
      if (req.body?.expires_in_days !== undefined) {
        const days = Number(req.body.expires_in_days);
        if (!Number.isInteger(days) || days < 1 || days > 3650) {
          next({
            type: ErrorType.InvalidParams,
            extraInfo: 'expires_in_days must be an integer between 1 and 3650',
          } as BrandoError);
          return;
        }
        expiresAt = new Date(now.getTime() + days * 24 * 60 * 60 * 1000);
      }

      const { accessKey, secretKey } = generateApiKeyPair();
      const created = await ApiKey.create({
        id: v4(),
        userId,
        name: rawName,
        accessKey,
        secretHash: hashApiKeySecret(secretKey),
        scopes: scopeResult.scopes.join(' '),
        expiresAt,
      });

      res.send(
        wrapRes({
          api_key: formatApiKeyItem(created.get(), secretKey, now),
        })
      );
    } catch (err) {
      next({
        type: ErrorType.DBError,
        extraInfo: String(err),
      } as BrandoError);
    }
  }
);

apiKeysRouter.delete<{ id: string }, Response<{}>>(
  '/:id',
  async (req, res, next) => {
    try {
      const userId = req.userId;
      if (!userId) {
        next({ type: ErrorType.NotLogin } as BrandoError);
        return;
      }

      const record = await ApiKey.findOne({
        where: { id: req.params.id, userId },
      });
      if (!record) {
        next({ type: ErrorType.ApiKeyNotFound } as BrandoError);
        return;
      }

      if (!record.get().revokedAt) {
        await record.update({ revokedAt: new Date() });
      }

      res.send(wrapRes({}));
    } catch (err) {
      next({
        type: ErrorType.DBError,
        extraInfo: String(err),
      } as BrandoError);
    }
  }
);

export { apiKeysRouter };
