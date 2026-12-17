export function buildOpenApiSpec(serverOrigin: string) {
  return {
    openapi: '3.1.0',
    info: {
      title: 'Brando Open API',
      version: '1.0.0',
      description:
        'Programmatic API for uploading photos (including HEIC and Motion/Live Photos) and managing Brando photo albums. Authenticate with HTTP Basic Auth (AccessKey:SecretKey) or X-Access-Key / X-Secret-Key headers.',
    },
    servers: [{ url: `${serverOrigin}/api/openapi/v1` }],
    components: {
      securitySchemes: {
        BasicAuth: {
          type: 'http',
          scheme: 'basic',
          description: 'Username = access_key (ak_...), Password = secret_key (sk_...)',
        },
        AccessKeyHeader: {
          type: 'apiKey',
          in: 'header',
          name: 'X-Access-Key',
        },
        SecretKeyHeader: {
          type: 'apiKey',
          in: 'header',
          name: 'X-Secret-Key',
        },
      },
      schemas: {
        PhotoInput: {
          type: 'object',
          required: ['imageId', 'title', 'description', 'isPost'],
          properties: {
            imageId: { type: 'string', description: 'Image ID returned by POST /images' },
            title: { type: 'string', description: 'Photo title' },
            description: { type: 'string', description: 'Photo caption/description (can be empty string)' },
            isPost: { type: 'boolean', description: 'Whether this photo is the album cover (at most one per album)' },
          },
        },
        AppendPhotoInput: {
          type: 'object',
          required: ['imageId', 'title'],
          properties: {
            imageId: { type: 'string', description: 'Image ID returned by POST /images' },
            title: { type: 'string', description: 'Photo title' },
            description: { type: 'string', default: '' },
            isPost: {
              type: 'boolean',
              default: false,
              description: 'Set true to replace the album cover with this photo',
            },
          },
        },
        AlbumWriteRequest: {
          type: 'object',
          required: ['mainArea', 'subArea', 'date', 'photos'],
          properties: {
            mainArea: { type: 'string', example: '深圳' },
            subArea: { type: 'string', example: '深圳湾公园' },
            date: { type: 'string', format: 'date-time', example: '2026-05-12T00:00:00.000Z' },
            photos: {
              type: 'array',
              items: { $ref: '#/components/schemas/PhotoInput' },
            },
          },
        },
      },
    },
    security: [
      { BasicAuth: [] },
      { AccessKeyHeader: [], SecretKeyHeader: [] },
    ],
    paths: {
      '/images': {
        post: {
          operationId: 'uploadImage',
          summary: 'Upload an image or Live/Motion Photo (scope: albums:write)',
          description:
            'Uploads a photo via multipart/form-data (field name: image). Supports jpg, jpeg, png, webp, bmp, gif, heic, heif. Automatically extracts EXIF and embedded Live/Motion Photo video if present, and deduplicates by SHA-256.',
          requestBody: {
            required: true,
            content: {
              'multipart/form-data': {
                schema: {
                  type: 'object',
                  required: ['image'],
                  properties: {
                    image: { type: 'string', format: 'binary' },
                  },
                },
              },
            },
          },
          responses: {
            '200': {
              description: 'Image uploaded (or deduplicated). Returns { code: 0, data: { imageId, image } }.',
            },
          },
        },
      },
      '/albums': {
        get: {
          operationId: 'listAlbums',
          summary: 'List albums with optional filters (scope: albums:read)',
          parameters: [
            { name: 'query', in: 'query', schema: { type: 'string' }, description: 'Keyword matching mainArea or subArea' },
            { name: 'start_date', in: 'query', schema: { type: 'string' }, description: 'YYYY-MM-DD' },
            { name: 'end_date', in: 'query', schema: { type: 'string' }, description: 'YYYY-MM-DD' },
            { name: 'page', in: 'query', schema: { type: 'integer', minimum: 1 } },
            { name: 'page_size', in: 'query', schema: { type: 'integer', minimum: 1 } },
          ],
          responses: {
            '200': { description: 'Returns { code: 0, data: { albums, total } }.' },
          },
        },
        post: {
          operationId: 'createAlbum',
          summary: 'Create a new album (scope: albums:write)',
          requestBody: {
            required: true,
            content: {
              'application/json': {
                schema: { $ref: '#/components/schemas/AlbumWriteRequest' },
              },
            },
          },
          responses: {
            '200': { description: 'Returns { code: 0, data: { albumId } }.' },
          },
        },
      },
      '/albums/{albumId}': {
        get: {
          operationId: 'getAlbum',
          summary: 'Get album details with photos and EXIF (scope: albums:read)',
          parameters: [
            { name: 'albumId', in: 'path', required: true, schema: { type: 'string' } },
          ],
          responses: {
            '200': { description: 'Returns { code: 0, data: { album } }.' },
          },
        },
        put: {
          operationId: 'updateAlbum',
          summary: 'Replace album metadata and photos (scope: albums:write)',
          parameters: [
            { name: 'albumId', in: 'path', required: true, schema: { type: 'string' } },
          ],
          requestBody: {
            required: true,
            content: {
              'application/json': {
                schema: { $ref: '#/components/schemas/AlbumWriteRequest' },
              },
            },
          },
          responses: {
            '200': { description: 'Returns { code: 0, data: {} }.' },
          },
        },
        delete: {
          operationId: 'deleteAlbum',
          summary: 'Delete an album (scope: albums:delete)',
          parameters: [
            { name: 'albumId', in: 'path', required: true, schema: { type: 'string' } },
          ],
          responses: {
            '200': { description: 'Returns { code: 0, data: {} }.' },
          },
        },
      },
      '/albums/{albumId}/photos': {
        post: {
          operationId: 'appendAlbumPhotos',
          summary: 'Append one or more photos to an existing album (scope: albums:write)',
          parameters: [
            { name: 'albumId', in: 'path', required: true, schema: { type: 'string' } },
          ],
          requestBody: {
            required: true,
            content: {
              'application/json': {
                schema: {
                  type: 'object',
                  required: ['photos'],
                  properties: {
                    photos: {
                      type: 'array',
                      minItems: 1,
                      items: { $ref: '#/components/schemas/AppendPhotoInput' },
                    },
                  },
                },
              },
            },
          },
          responses: {
            '200': { description: 'Returns updated { code: 0, data: { album } }.' },
          },
        },
      },
    },
  };
}
