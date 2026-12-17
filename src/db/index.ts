import { DataTypes } from 'sequelize';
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
    // Safely ensure newly added tables/columns exist in production without full alter
    await ApiKey.sync();
    const queryInterface = sequelize.getQueryInterface();
    const imagesColumns = await queryInterface.describeTable('images');
    if (!imagesColumns.live_photo) {
      await queryInterface.addColumn('images', 'live_photo', {
        type: DataTypes.JSON,
        allowNull: true,
      });
      dbLogger.info('Added live_photo column to images table.');
    }
  }
};
