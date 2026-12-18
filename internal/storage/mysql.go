package storage

import (
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/shyrii-delbert/brando-node/internal/model"
)

func NewMySQL(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger:  logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("connect mysql: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

// EnsureSchema mirrors legacy brando-node startup sync behavior:
// - non-prod: AutoMigrate all models
// - prod: safely ensure `api_keys` table and `images.live_photo` column exist without altering legacy tables
func EnsureSchema(db *gorm.DB, prod bool) error {
	if !prod {
		return db.AutoMigrate(&model.Album{}, &model.Photo{}, &model.Image{}, &model.ApiKey{})
	}
	if !db.Migrator().HasTable(&model.ApiKey{}) {
		if err := db.Migrator().CreateTable(&model.ApiKey{}); err != nil {
			return fmt.Errorf("create api_keys table: %w", err)
		}
		slog.Info("created api_keys table")
	}
	if db.Migrator().HasTable(&model.Photo{}) && !db.Migrator().HasColumn(&model.Photo{}, "sort") {
		if err := db.Migrator().AddColumn(&model.Photo{}, "Sort"); err != nil {
			return fmt.Errorf("add photos.sort column: %w", err)
		}
		slog.Info("added sort column to photos table")
	}
	if db.Migrator().HasTable(&model.Image{}) && !db.Migrator().HasColumn(&model.Image{}, "live_photo") {
		if err := db.Migrator().AddColumn(&model.Image{}, "LivePhoto"); err != nil {
			return fmt.Errorf("add images.live_photo column: %w", err)
		}
		slog.Info("added live_photo column to images table")
	}
	if db.Migrator().HasTable(&model.Album{}) {
		for _, col := range [][2]string{
			{"unified_caption", "UnifiedCaption"},
			{"caption_title", "CaptionTitle"},
			{"caption_description", "CaptionDescription"},
		} {
			if !db.Migrator().HasColumn(&model.Album{}, col[0]) {
				if err := db.Migrator().AddColumn(&model.Album{}, col[1]); err != nil {
					return fmt.Errorf("add albums.%s column: %w", col[0], err)
				}
				slog.Info("added column to albums table", "column", col[0])
			}
		}
	}
	if db.Migrator().HasTable(&model.Image{}) && !db.Migrator().HasColumn(&model.Image{}, "hdr") {
		if err := db.Migrator().AddColumn(&model.Image{}, "HDR"); err != nil {
			return fmt.Errorf("add images.hdr column: %w", err)
		}
		slog.Info("added hdr column to images table")
	}
	return nil
}
