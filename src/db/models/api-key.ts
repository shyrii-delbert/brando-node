import { DataTypes, Model } from 'sequelize';
import { sequelize } from '$db/connection';
import type { ApiKeyModel } from '$typings/api-keys';

export class ApiKey extends Model<ApiKeyModel> {}

ApiKey.init(
  {
    id: {
      type: DataTypes.UUID,
      defaultValue: DataTypes.UUIDV4,
      primaryKey: true,
      unique: true,
    },
    userId: {
      type: DataTypes.INTEGER,
      allowNull: false,
      field: 'user_id',
    },
    name: {
      type: DataTypes.STRING(64),
      allowNull: false,
    },
    accessKey: {
      type: DataTypes.STRING(64),
      allowNull: false,
      unique: true,
      field: 'access_key',
    },
    secretHash: {
      type: DataTypes.CHAR(64),
      allowNull: false,
      field: 'secret_hash',
    },
    scopes: {
      type: DataTypes.STRING(255),
      allowNull: false,
    },
    expiresAt: {
      type: DataTypes.DATE,
      allowNull: true,
      field: 'expires_at',
    },
    lastUsedAt: {
      type: DataTypes.DATE,
      allowNull: true,
      field: 'last_used_at',
    },
    revokedAt: {
      type: DataTypes.DATE,
      allowNull: true,
      field: 'revoked_at',
    },
  },
  {
    sequelize,
    tableName: 'api_keys',
    indexes: [
      { unique: true, fields: ['access_key'] },
      { fields: ['user_id'] },
    ],
  }
);
