package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
)

const (
	DefaultPort             = "8088"
	DefaultSessionCookieKey = "brando_session"
)

type Config struct {
	Port     string
	Prod     bool
	LogLevel string

	MySQLDSN string

	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCRedirectURI  string
	SessionSecret    string
	SessionCookieKey string

	S3SecretID     string
	S3SecretKey    string
	BucketEndpoint string
	BucketRegion   string
	BucketName     string
	CDNPrefix      string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	dbHost, err := mustEnv("DB_HOST")
	if err != nil {
		return nil, err
	}
	dbUser, err := mustEnv("DB_USER")
	if err != nil {
		return nil, err
	}
	dbPass, err := mustEnv("DB_PASS")
	if err != nil {
		return nil, err
	}
	dbName, err := mustEnv("DB_NAME")
	if err != nil {
		return nil, err
	}

	s3SecretID, err := mustEnv("SECRET_ID")
	if err != nil {
		return nil, err
	}
	s3SecretKey, err := mustEnv("SECRET_KEY")
	if err != nil {
		return nil, err
	}
	bucketRegion, err := mustEnv("BUCKET_REGION")
	if err != nil {
		return nil, err
	}
	bucketName, err := mustEnv("IMAGES_BUCKET_NAME")
	if err != nil {
		return nil, err
	}
	cdnPrefix, err := mustEnv("CDN_PREFIX")
	if err != nil {
		return nil, err
	}

	nodeEnv := strings.TrimSpace(os.Getenv("NODE_ENV"))
	_, prodFlag := os.LookupEnv("PROD")
	prod := prodFlag || strings.EqualFold(nodeEnv, "production")

	return &Config{
		Port:             envOrDefault("PORT", DefaultPort),
		Prod:             prod,
		LogLevel:         envOrDefault("LOG_LEVEL", "info"),
		MySQLDSN:         BuildMySQLDSN(dbHost, os.Getenv("DB_PORT"), dbUser, dbPass, dbName),
		OIDCIssuer:       strings.TrimRight(strings.TrimSpace(os.Getenv("OIDC_ISSUER")), "/"),
		OIDCClientID:     strings.TrimSpace(os.Getenv("OIDC_CLIENT_ID")),
		OIDCClientSecret: strings.TrimSpace(os.Getenv("OIDC_CLIENT_SECRET")),
		OIDCRedirectURI:  strings.TrimSpace(os.Getenv("OIDC_REDIRECT_URI")),
		SessionSecret:    strings.TrimSpace(os.Getenv("SESSION_SECRET")),
		SessionCookieKey: envOrDefault("SESSION_COOKIE_KEY", DefaultSessionCookieKey),
		S3SecretID:       s3SecretID,
		S3SecretKey:      s3SecretKey,
		BucketEndpoint:   strings.TrimSpace(os.Getenv("BUCKET_ENDPOINT")),
		BucketRegion:     bucketRegion,
		BucketName:       bucketName,
		CDNPrefix:        cdnPrefix,
	}, nil
}

func BuildMySQLDSN(host, port, user, pass, dbName string) string {
	addr := strings.TrimSpace(host)
	if !strings.Contains(addr, ":") {
		p := strings.TrimSpace(port)
		if p == "" {
			p = "3306"
		}
		addr = addr + ":" + p
	}
	mc := mysqldriver.NewConfig()
	mc.User = user
	mc.Passwd = pass
	mc.Net = "tcp"
	mc.Addr = addr
	mc.DBName = dbName
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Timeout = 10 * time.Second
	mc.Params = map[string]string{
		"charset": "utf8mb4",
	}
	return mc.FormatDSN()
}

func (c *Config) CDNURL(path string) string {
	return c.CDNPrefix + path
}

func mustEnv(key string) (string, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return "", fmt.Errorf("missing required environment variable: %s", key)
	}
	return v, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
