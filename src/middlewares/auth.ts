import { ErrorType } from '$consts/errors';
import { BrandoError, ErrorRes } from '$typings/errors';
import { Response } from '$typings/response';
import { brandoLogger } from '$logger';
import { SessionPayload, verifyPayload } from '$utils/oidc';
import { RequestHandler } from 'express';
import { getSessionCookieKey } from './session-cookie';

export const auth: RequestHandler<{}, Response<ErrorRes>> = (
  req,
  _res,
  next
) => {
  const sessionCookieKey = getSessionCookieKey();
  const token = req.cookies?.[sessionCookieKey];
  const secret = process.env.SESSION_SECRET?.trim();

  if (!secret) {
    brandoLogger.error('[auth] SESSION_SECRET is not configured');
    next({ type: ErrorType.ServiceInternalError } as BrandoError);
    return;
  }

  const session = verifyPayload<SessionPayload>(token, secret);
  if (!session?.user) {
    next({ type: ErrorType.NotLogin } as BrandoError);
    return;
  }

  req.user = session.user;
  req.userId = session.user.id;
  next();
};
