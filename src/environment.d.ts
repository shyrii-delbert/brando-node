import type { User } from '$typings/user';

declare global {
  namespace NodeJS {
    interface ProcessEnv {
      DB_HOST: string;
      DB_USER: string;
      DB_PASS: string;
      DB_NAME: string;
      OIDC_ISSUER: string;
      OIDC_CLIENT_ID: string;
      OIDC_CLIENT_SECRET: string;
      OIDC_REDIRECT_URI: string;
      SESSION_SECRET: string;
      SESSION_COOKIE_KEY?: string;
      SECRET_ID: string;
      SECRET_KEY: string;
      BUCKET_ENDPOINT?: string;
      BUCKET_REGION: string;
      IMAGES_BUCKET_NAME: string;
      CDN_PREFIX: string;
    }
  }

  namespace Express {
    export interface Request {
      userId?: number;
      user?: User;
    }
  }
}

export {};
