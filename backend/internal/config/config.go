package config

import (
	"errors"
	"os"
	"time"
)

const JWTExpiration = 6 * time.Hour

// Config holds all application configuration loaded from environment variables.
type Config struct {
	DatabaseURL   string
	JWTSecret     string
	UploadDir     string
	DomainDir     string
	AppEnv        string
	Port          string
	AdminEmail    string
	AdminPassword string
	FrontendURL   string
}

// Load reads configuration from environment variables.
// Returns an error if any required variable is missing.
func Load() (*Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required but not set")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("JWT_SECRET is required but not set")
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	domainDir := os.Getenv("DOMAIN_DIR")
	if domainDir == "" {
		domainDir = "../../data"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}

	return &Config{
		DatabaseURL:   databaseURL,
		JWTSecret:     jwtSecret,
		UploadDir:     uploadDir,
		DomainDir:     domainDir,
		AppEnv:        appEnv,
		Port:          port,
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		FrontendURL:   frontendURL,
	}, nil
}

// IsProduction returns true when the application is running in production mode.
func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

// CookieSecure returns true when cookies should use the Secure flag (i.e., in production).
func (c *Config) CookieSecure() bool {
	return c.IsProduction()
}

// HasAdminCredentials returns true when both ADMIN_EMAIL and ADMIN_PASSWORD are set.
func (c *Config) HasAdminCredentials() bool {
	return c.AdminEmail != "" && c.AdminPassword != ""
}
