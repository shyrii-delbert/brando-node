package model

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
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
	raw, ok := unwrapJSONBytes(src)
	if !ok || raw[0] != '{' {
		*p = nil
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	out := make(ProxiedMap, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok && s != "" {
			out[k] = s
		}
	}
	*p = out
	return nil
}

// JSONObject stores arbitrary EXIF JSON objects without failing on legacy rows
// that may contain numeric/mixed-type values or double-encoded JSON strings.
type JSONObject map[string]any

func (j JSONObject) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	b, err := json.Marshal(j)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (j *JSONObject) Scan(src any) error {
	raw, ok := unwrapJSONBytes(src)
	if !ok || raw[0] != '{' {
		*j = nil
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*j = out
	return nil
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
	raw, ok := unwrapJSONBytes(src)
	if !ok {
		return nil
	}
	return json.Unmarshal(raw, l)
}

type HDRInfo struct {
	Format   string  `json:"format"`
	Headroom float64 `json:"headroom,omitempty"`
}

func (h *HDRInfo) Value() (driver.Value, error) {
	if h == nil {
		return nil, nil
	}
	b, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (h *HDRInfo) Scan(src any) error {
	raw, ok := unwrapJSONBytes(src)
	if !ok {
		return nil
	}
	return json.Unmarshal(raw, h)
}

func unwrapJSONBytes(src any) ([]byte, bool) {
	if src == nil {
		return nil, false
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return nil, false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, false
	}
	// Unwrap double-encoded JSON strings written by older Sequelize/MariaDB drivers.
	if raw[0] == '"' {
		var inner string
		if err := json.Unmarshal(raw, &inner); err == nil {
			raw = bytes.TrimSpace([]byte(inner))
			if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
				return nil, false
			}
		}
	}
	return raw, true
}

func StrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func BoolVal(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func IntVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func TimeVal(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}

func StrPtr(v string) *string { return &v }
func BoolPtr(v bool) *bool    { return &v }
func IntPtr(v int) *int       { return &v }
func TimePtr(v time.Time) *time.Time {
	return &v
}

type Album struct {
	ID                 string     `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	Date               *time.Time `gorm:"column:date;type:datetime" json:"date"`
	MainArea           *string    `gorm:"column:main_area;type:varchar(255);default:''" json:"mainArea"`
	SubArea            *string    `gorm:"column:sub_area;type:varchar(255);default:''" json:"subArea"`
	UnifiedCaption     *bool      `gorm:"column:unified_caption;type:tinyint(1);default:0" json:"unifiedCaption"`
	CaptionTitle       *string    `gorm:"column:caption_title;type:varchar(255);default:''" json:"captionTitle"`
	CaptionDescription *string    `gorm:"column:caption_description;type:text" json:"captionDescription"`
	CreatedAt          *time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt          *time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	Photos             []Photo    `gorm:"foreignKey:AlbumID;references:ID" json:"photos,omitempty"`
}

func (Album) TableName() string { return "albums" }

type Photo struct {
	ID          string     `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	IsPost      *bool      `gorm:"column:is_post;type:tinyint(1);default:0" json:"isPost"`
	Title       *string    `gorm:"column:title;type:varchar(255);default:''" json:"title"`
	Description *string    `gorm:"column:description;type:varchar(255);default:''" json:"description"`
	Sort        *int       `gorm:"column:sort;type:int;default:0" json:"sort"`
	AlbumID     *string    `gorm:"column:album_id;type:char(36);index" json:"-"`
	CreatedAt   *time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt   *time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	Image       *Image     `gorm:"foreignKey:ImageID;references:ID" json:"image,omitempty"`
}

func (Photo) TableName() string { return "photos" }

type Image struct {
	ID         string     `gorm:"column:id;type:char(36);primaryKey" json:"id"`
	SHA256     *string    `gorm:"column:sha256;type:varchar(255);index" json:"sha256,omitempty"`
	Proxied    ProxiedMap `gorm:"column:proxied;type:json" json:"proxied"`
	Exif       JSONObject `gorm:"column:exif;type:json" json:"exif"`
	ObjectPath *string    `gorm:"column:object_path;type:varchar(255);not null" json:"objectPath"`
	LivePhoto  *LivePhoto `gorm:"column:live_photo;type:json" json:"livePhoto,omitempty"`
	HDR        *HDRInfo   `gorm:"column:hdr;type:json" json:"hdr,omitempty"`
	// ImageID is the legacy Sequelize FK column on `images` referencing `photos.id`.
	ImageID   *string    `gorm:"column:image_id;type:char(36);index" json:"-"`
	CreatedAt *time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt *time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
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
