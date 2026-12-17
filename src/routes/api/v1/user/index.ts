import { Router } from 'express';
import { Response } from '$typings/response';
import { User } from '$typings/user';
import { ErrorType } from '$consts/errors';
import { wrapRes } from '$utils';

export const userRouter = Router({ mergeParams: true });
userRouter
  .route('/')
  .get<{}, Response<{ user: User }>, {}>((req, res, next) => {
    if (!req.user) {
      next({ type: ErrorType.NotLogin });
      return;
    }
    res.send(wrapRes({ user: req.user }));
  });
