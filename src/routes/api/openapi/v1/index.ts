import { Router } from 'express';
import { requireApiKey } from '$middlewares/api-key-auth';
import {
  handleAppendAlbumPhotos,
  handleCreateAlbum,
  handleDeleteAlbum,
  handleGetAlbum,
  handleListAlbums,
  handleUpdateAlbum,
} from '$routes/api/v1/albums';
import {
  createUploadImageHandler,
  imageUploadMiddleware,
} from '$routes/api/v1/images';
import { buildOpenApiSpec } from './spec';

const openApiV1Router = Router({ mergeParams: true });

openApiV1Router.get('/openapi.json', (req, res) => {
  const forwardedProto = req.headers['x-forwarded-proto'];
  const proto =
    typeof forwardedProto === 'string'
      ? forwardedProto.split(',')[0].trim()
      : req.protocol || 'https';
  const host = req.get('host') || 'localhost:8088';
  res.json(buildOpenApiSpec(`${proto}://${host}`));
});

openApiV1Router.post(
  '/images',
  requireApiKey('albums:write'),
  imageUploadMiddleware,
  createUploadImageHandler({ includeImage: true })
);

openApiV1Router.get('/albums', requireApiKey('albums:read'), handleListAlbums);
openApiV1Router.post(
  '/albums',
  requireApiKey('albums:write'),
  handleCreateAlbum
);
openApiV1Router.get(
  '/albums/:albumId',
  requireApiKey('albums:read'),
  handleGetAlbum
);
openApiV1Router.put(
  '/albums/:albumId',
  requireApiKey('albums:write'),
  handleUpdateAlbum
);
openApiV1Router.post(
  '/albums/:albumId/photos',
  requireApiKey('albums:write'),
  handleAppendAlbumPhotos
);
openApiV1Router.delete(
  '/albums/:albumId',
  requireApiKey('albums:delete'),
  handleDeleteAlbum
);

export const registerOpenApiRoutes = (app: Router) => {
  app.use('/openapi/v1', openApiV1Router);
};
