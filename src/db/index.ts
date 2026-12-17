import { dbLogger } from '$logger';
import { sequelize } from './connection';
import { ApiKey } from './models/api-key';

export * from './models';

export const init = async () => {
  await sequelize.authenticate();
  dbLogger.info('Connection has been established successfully.');
  if (process.env.NODE_ENV !== 'production') {
    await sequelize.sync({ alter: true });
  } else {
    // Ensure newly added tables exist without altering existing production tables
    await ApiKey.sync();
  }
};
