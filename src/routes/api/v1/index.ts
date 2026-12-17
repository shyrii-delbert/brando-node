import { Router } from 'express';
import { imagesRouter } from './images';
import { albumsRouter } from './albums';
import { userRouter } from './user';
import { authRouter } from './auth';
import { apiKeysRouter } from './api-keys';
import { auth } from '$middlewares/auth';

const v1Router = Router({ mergeParams: true });

v1Router.use('/auth', authRouter);
v1Router.use('/images', auth, imagesRouter);
v1Router.use('/albums', albumsRouter);
v1Router.use('/user', auth, userRouter);
v1Router.use('/api-keys', auth, apiKeysRouter);

export const registerRoutes = (app: Router) => {
  app.use('/v1', v1Router);
};
