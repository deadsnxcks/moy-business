package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	pkgconfig "moy-business/pkg/config"
)

type Config struct {
	Env      string         `env:"APP_ENV" env-default:"local"`
	HTTP     HTTPConfig     `env-prefix:"HTTP_"`
	Database DatabaseConfig `env-prefix:"DATABASE_"`
	App      AppConfig
	Auth     AuthConfig
	Files    FilesConfig
	AI       AIConfig
	Seed     SeedConfig
	Demo     DemoConfig
}

type HTTPConfig struct {
	Port            int           `env:"PORT" env-default:"8080"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" env-default:"10s"`
	ReadTimeout     time.Duration `env:"READ_TIMEOUT" env-default:"15s"`
	WriteTimeout    time.Duration `env:"WRITE_TIMEOUT" env-default:"30s"`
}

type DatabaseConfig struct {
	Host     string `env:"HOST" env-default:"localhost"`
	Port     int    `env:"PORT" env-default:"5432"`
	User     string `env:"USER" env-default:"postgres"`
	Password string `env:"PASSWORD" env-required:"true"`
	Name     string `env:"NAME" env-default:"moy_business"`
	SSLMode  string `env:"SSL_MODE" env-default:"disable"`
}

func (d DatabaseConfig) URL(scheme string) string {
	u := url.URL{
		Scheme:   scheme,
		User:     url.UserPassword(d.User, d.Password),
		Host:     net.JoinHostPort(d.Host, strconv.Itoa(d.Port)),
		Path:     d.Name,
		RawQuery: "sslmode=" + d.SSLMode,
	}

	return u.String()
}

type AppConfig struct {
	FrontendBaseURL      string        `env:"FRONTEND_BASE_URL" env-default:"http://localhost:5173"`
	CORSAllowedOrigins   string        `env:"CORS_ALLOWED_ORIGINS" env-default:"http://localhost:5173"`
	CorporateEmailDomain string        `env:"CORPORATE_EMAIL_DOMAIN" env-default:"stell-demo.example"`
	InvitationTTL        time.Duration `env:"INVITATION_TTL" env-default:"48h"`
}

type AuthConfig struct {
	SessionTTL time.Duration `env:"AUTH_SESSION_TTL" env-default:"24h"`
}

type FilesConfig struct {
	StorageDir    string `env:"FILE_STORAGE_DIR" env-default:"./data/files"`
	MaxPDFBytes   int64  `env:"FILE_MAX_PDF_BYTES" env-default:"20971520"`
	MaxImageBytes int64  `env:"FILE_MAX_IMAGE_BYTES" env-default:"5242880"`
}

type AIConfig struct {
	ServiceURL          string `env:"AI_SERVICE_URL" env-default:"http://localhost:8000"`
	InternalToken       string `env:"AI_INTERNAL_TOKEN" env-default:""`
	ChatTimeoutSeconds  int    `env:"AI_CHAT_TIMEOUT_SECONDS" env-default:"45"`
	IndexTimeoutSeconds int    `env:"AI_INDEX_TIMEOUT_SECONDS" env-default:"60"`
}

func (c AIConfig) ChatTimeout() time.Duration {
	return time.Duration(c.ChatTimeoutSeconds) * time.Second
}

func (c AIConfig) IndexTimeout() time.Duration {
	return time.Duration(c.IndexTimeoutSeconds) * time.Second
}

type SeedConfig struct {
	AdminEmail    string `env:"ADMIN_EMAIL" env-default:"admin@stell-demo.example"`
	AdminPassword string `env:"ADMIN_PASSWORD" env-default:"admin123"`
}

type DemoConfig struct {
	DataDir string `env:"DEMO_DATA_DIR" env-default:"./demo-data"`
}

func MustLoad() *Config {
	return pkgconfig.MustLoad[Config]()
}

func (c *Config) Validate() error {
	if c.Database.Password == "" {
		return fmt.Errorf("DATABASE_PASSWORD is required")
	}

	return nil
}
