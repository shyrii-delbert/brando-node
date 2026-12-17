package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

type ProxiedMap map[string]string

func (p ProxiedMap) Value() (driver.Value, error) {
	if p == nil {
		return nil, nil
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (p *ProxiedMap) Scan(src any) error {
	return scanJSON(src, p)
}

type ExifData struct {
	Manufacturer *string  `json:"manufacturer,omitempty"`
	Model        *string  `json:"model,omitempty"`
	DateTime     *string  `json:"dateTime,omitempty"`
	ExposureTime *string  `json:"exposureTime,omitempty"`
	EV           *string  `json:"ev,omitempty"`
	FNumber      *string  `json:"fNumber,omitempty"`
	ISO          *string  `json:"iso,omitempty"`
	FocalLength  *string  `json:"focalLength,omitempty"`
	Lens         *string  `json:"lens,omitempty"`
	GPSLongitude *float64 `json:"gpsLongitude,omitempty"`
	GPSLatitude  *float64 `json:"gpsLatitude,omitempty"`
}

func (e *ExifData) Value() (driver.Value, error) {
	if e == nil {
		return nil, nil
	}
	b, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (e *ExifData) Scan(src any) error {
	return scanJSON(src, e)
}

type LivePhoto struct {
	VideoPath               string `json:"videoPath"`
	MIME                    string `json:"mime"`
	PresentationTimestampUs *int64 `json:"presentationTimestampUs,omitempty"`
}

func (l *LivePhoto) Value() (driver.Value, error) {
	if l == nil {
		return nil, nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *LivePhoto) Scan(src any) error {
	return scanJSON(src, l)
}

func scanJSON(src any, dst any) error {
	if src == nil {
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported JSON scan type %T", src)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

type Album struct {
	ID        string    `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	Date      time.Time `gorm:"column:date;type:datetime" json:"date"`
	MainArea  string    `gorm:"column:main_area;type:varchar(255);default:''" json:"mainArea"`
	SubArea   string    `gorm:"column:sub_area;type:varchar(255);default:''" json:"subArea"`
	CreatedAt time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	Photos    []Photo   `gorm:"foreignKey:AlbumID;references:ID" json:"photos,omitempty"`
}

func (Album) TableName() string { return "albums" }

type Photo struct {
	ID          string    `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	IsPost      bool      `gorm:"column:is_post;type:tinyint(1);default:0" json:"isPost"`
	Title       string    `gorm:"column:title;type:varchar(255);default:''" json:"title"`
	Description string    `gorm:"column:description;type:varchar(255);default:''" json:"description"`
	Sort        int       `gorm:"column:sort;type:int;default:0" json:"sort"`
	AlbumID     *string   `gorm:"column:album_id;type:char(36);index" json:"-"`
	CreatedAt   time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	Image       *Image    `gorm:"foreignKey:ImageID;references:ID" json:"image,omitempty"`
}

func (Photo) TableName() string { return "photos" }

type Image struct {
	ID         string     `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	SHA256     *string    `gorm:"column:sha256;type:varchar(255);index" json:"sha256,omitempty"`
	Proxied    ProxiedMap `gorm:"column:proxied;type:json" json:"proxied"`
	Exif       *ExifData  `gorm:"column:exif;type:json" json:"exif"`
	ObjectPath string     `gorm:"column:object_path;type:varchar(255);not null" json:"objectPath"`
	LivePhoto  *LivePhoto `gorm:"column:live_photo;type:json" json:"livePhoto,omitempty"`
	// ImageID is the legacy Sequelize FK column on `images` referencing `photos.id`.
	ImageID   *string   `gorm:"column:image_id;type:char(36);index" json:"-"`
	CreatedAt time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

func (Image) TableName() string { return "images" }

type ApiKey struct {
	ID         string     `gorm:"column:id;type:char(36);primaryKey"`
	UserID     int        `gorm:"column:user_id;not null;index"`
	Name       string     `gorm:"column:name;type:varchar(64);not null"`
	AccessKey  string     `gorm:"column:access_key;type:varchar(64);not null;uniqueIndex"`
	SecretHash string     `gorm:"column:secret_hash;type:char(64);not null"`
	Scopes     string     `gorm:"column:scopes;type:varchar(255);not null"`
	ExpiresAt  *time.Time `gorm:"column:expires_at;type:datetime"`
	LastUsedAt *time.Time `gorm:"column:last_used_at;type:datetime"`
	RevokedAt  *time.Time `gorm:"column:revoked_at;type:datetime"`
	CreatedAt  time.Time  `gorm:"column:createdAt;autoCreateTime"`
	UpdatedAt  time.Time  `gorm:"column:updatedAt;autoUpdateTime"`
}

func (ApiKey) TableName() string { return "api_keys" }
