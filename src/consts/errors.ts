import { StatusCodes } from 'http-status-codes';

export enum ErrorType {
  'ServiceInternalError' = 'ServiceInternalError',
  'InvalidParams' = 'InvalidParams',
  'ImageNotSupport' = 'ImageNotSupport',
  'ImageNotFound' = 'ImageNotFound',
  'ImageNotUploaded' = 'ImageNotUploaded',
  'AlbumNotFound' = 'AlbumNotFound',
  'STSError' = 'STSError',
  'DBError' = 'DBError',
  'S3Error' = 'S3Error',
  'NotLogin' = 'NotLogin',
  'InvalidApiKey' = 'InvalidApiKey',
  'Forbidden' = 'Forbidden',
  'ApiKeyNotFound' = 'ApiKeyNotFound',
}

export const ErrorHttpCode = {
  [ErrorType.NotLogin]: StatusCodes.UNAUTHORIZED,
  [ErrorType.InvalidApiKey]: StatusCodes.UNAUTHORIZED,
  [ErrorType.Forbidden]: StatusCodes.FORBIDDEN,
  [ErrorType.ApiKeyNotFound]: StatusCodes.NOT_FOUND,
  [ErrorType.ServiceInternalError]: StatusCodes.INTERNAL_SERVER_ERROR,
  [ErrorType.ImageNotSupport]: StatusCodes.UNSUPPORTED_MEDIA_TYPE,
  [ErrorType.ImageNotFound]: StatusCodes.NOT_FOUND,
  [ErrorType.ImageNotUploaded]: StatusCodes.FORBIDDEN,
  [ErrorType.InvalidParams]: StatusCodes.BAD_REQUEST,
  [ErrorType.AlbumNotFound]: StatusCodes.NOT_FOUND,
  [ErrorType.STSError]: StatusCodes.INTERNAL_SERVER_ERROR,
  [ErrorType.DBError]: StatusCodes.INTERNAL_SERVER_ERROR,
  [ErrorType.S3Error]: StatusCodes.INTERNAL_SERVER_ERROR,
};

export const ErrorCode = {
  [ErrorType.ServiceInternalError]: -1,
  [ErrorType.NotLogin]: -2,
  [ErrorType.InvalidApiKey]: -3,
  [ErrorType.ImageNotSupport]: 1001,
  [ErrorType.InvalidParams]: 1002,
  [ErrorType.ImageNotFound]: 1003,
  [ErrorType.ImageNotUploaded]: 1004,
  [ErrorType.AlbumNotFound]: 1005,
  [ErrorType.Forbidden]: 1006,
  [ErrorType.ApiKeyNotFound]: 1007,
  [ErrorType.STSError]: 2001,
  [ErrorType.DBError]: 3001,
  [ErrorType.S3Error]: 4001,
};

const unexpectedErrorMsg =
  'Unexpected error occurred, please contact delbertbeta@live.com for help';

export const ErrorMsg = {
  [ErrorType.NotLogin]: 'Login required',
  [ErrorType.InvalidApiKey]: 'Invalid, expired, or revoked API key',
  [ErrorType.Forbidden]: 'Insufficient API key scope',
  [ErrorType.ApiKeyNotFound]: 'Requested API key is not found',
  [ErrorType.ServiceInternalError]: unexpectedErrorMsg,
  [ErrorType.ImageNotSupport]: 'This imageType is not supported',
  [ErrorType.ImageNotFound]: 'Requested image is not found',
  [ErrorType.ImageNotUploaded]: 'Requested image is not uploaded',
  [ErrorType.InvalidParams]: 'Invalid params',
  [ErrorType.AlbumNotFound]: 'Requested album is not found',
  [ErrorType.STSError]: unexpectedErrorMsg,
  [ErrorType.DBError]: unexpectedErrorMsg,
  [ErrorType.S3Error]: unexpectedErrorMsg,
};
