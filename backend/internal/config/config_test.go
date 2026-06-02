package config

import (
	"os"
	"testing"
	"time"
)

func setEnv(t *testing.T, key, value string) {
	t.Helper()
	t.Setenv(key, value)
}

func setRequiredEnv(t *testing.T) {
	t.Helper()
	setEnv(t, "DATABASE_URL", "postgres://user:pass@localhost:5432/testdb")
	setEnv(t, "JWT_SECRET", "test-secret")
}

func TestLoad_RequiredFields(t *testing.T) {
	t.Run("returns error when DATABASE_URL is missing", func(t *testing.T) {
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("JWT_SECRET")
		_, err := Load()
		if err == nil {
			t.Fatal("expected error when DATABASE_URL is not set, got nil")
		}
	})

	t.Run("returns error when JWT_SECRET is missing", func(t *testing.T) {
		setEnv(t, "DATABASE_URL", "postgres://user:pass@localhost:5432/testdb")
		os.Unsetenv("JWT_SECRET")
		_, err := Load()
		if err == nil {
			t.Fatal("expected error when JWT_SECRET is not set, got nil")
		}
	})

	t.Run("succeeds when required fields are set", func(t *testing.T) {
		setRequiredEnv(t)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if cfg.DatabaseURL != "postgres://user:pass@localhost:5432/testdb" {
			t.Errorf("unexpected DatabaseURL: %s", cfg.DatabaseURL)
		}
		if cfg.JWTSecret != "test-secret" {
			t.Errorf("unexpected JWTSecret: %s", cfg.JWTSecret)
		}
	})
}

func TestLoad_DefaultValues(t *testing.T) {
	setRequiredEnv(t)
	os.Unsetenv("UPLOAD_DIR")
	os.Unsetenv("APP_ENV")
	os.Unsetenv("PORT")
	os.Unsetenv("FRONTEND_URL")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.UploadDir != "./uploads" {
		t.Errorf("expected UploadDir './uploads', got '%s'", cfg.UploadDir)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("expected AppEnv 'development', got '%s'", cfg.AppEnv)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected Port '8080', got '%s'", cfg.Port)
	}
	if cfg.FrontendURL != "http://localhost:3000" {
		t.Errorf("expected FrontendURL 'http://localhost:3000', got '%s'", cfg.FrontendURL)
	}
}

func TestLoad_OptionalOverrides(t *testing.T) {
	setRequiredEnv(t)
	setEnv(t, "UPLOAD_DIR", "/var/uploads")
	setEnv(t, "APP_ENV", "production")
	setEnv(t, "PORT", "9090")
	setEnv(t, "FRONTEND_URL", "https://example.com")
	setEnv(t, "ADMIN_EMAIL", "admin@example.com")
	setEnv(t, "ADMIN_PASSWORD", "s3cr3t")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.UploadDir != "/var/uploads" {
		t.Errorf("expected UploadDir '/var/uploads', got '%s'", cfg.UploadDir)
	}
	if cfg.AppEnv != "production" {
		t.Errorf("expected AppEnv 'production', got '%s'", cfg.AppEnv)
	}
	if cfg.Port != "9090" {
		t.Errorf("expected Port '9090', got '%s'", cfg.Port)
	}
	if cfg.FrontendURL != "https://example.com" {
		t.Errorf("expected FrontendURL 'https://example.com', got '%s'", cfg.FrontendURL)
	}
	if cfg.AdminEmail != "admin@example.com" {
		t.Errorf("expected AdminEmail 'admin@example.com', got '%s'", cfg.AdminEmail)
	}
	if cfg.AdminPassword != "s3cr3t" {
		t.Errorf("expected AdminPassword 's3cr3t', got '%s'", cfg.AdminPassword)
	}
}

func TestIsProduction(t *testing.T) {
	t.Run("returns true in production", func(t *testing.T) {
		cfg := &Config{AppEnv: "production"}
		if !cfg.IsProduction() {
			t.Error("expected IsProduction() to return true")
		}
	})

	t.Run("returns false in development", func(t *testing.T) {
		cfg := &Config{AppEnv: "development"}
		if cfg.IsProduction() {
			t.Error("expected IsProduction() to return false")
		}
	})
}

func TestCookieSecure(t *testing.T) {
	t.Run("returns true in production", func(t *testing.T) {
		cfg := &Config{AppEnv: "production"}
		if !cfg.CookieSecure() {
			t.Error("expected CookieSecure() to return true in production")
		}
	})

	t.Run("returns false outside production", func(t *testing.T) {
		cfg := &Config{AppEnv: "development"}
		if cfg.CookieSecure() {
			t.Error("expected CookieSecure() to return false in development")
		}
	})
}

func TestHasAdminCredentials(t *testing.T) {
	t.Run("returns true when both email and password are set", func(t *testing.T) {
		cfg := &Config{AdminEmail: "admin@example.com", AdminPassword: "secret"}
		if !cfg.HasAdminCredentials() {
			t.Error("expected HasAdminCredentials() to return true")
		}
	})

	t.Run("returns false when email is missing", func(t *testing.T) {
		cfg := &Config{AdminEmail: "", AdminPassword: "secret"}
		if cfg.HasAdminCredentials() {
			t.Error("expected HasAdminCredentials() to return false when email is empty")
		}
	})

	t.Run("returns false when password is missing", func(t *testing.T) {
		cfg := &Config{AdminEmail: "admin@example.com", AdminPassword: ""}
		if cfg.HasAdminCredentials() {
			t.Error("expected HasAdminCredentials() to return false when password is empty")
		}
	})

	t.Run("returns false when both are missing", func(t *testing.T) {
		cfg := &Config{AdminEmail: "", AdminPassword: ""}
		if cfg.HasAdminCredentials() {
			t.Error("expected HasAdminCredentials() to return false when both are empty")
		}
	})
}

func TestJWTExpiration(t *testing.T) {
	if JWTExpiration != 6*time.Hour {
		t.Errorf("expected JWTExpiration to be 6h, got %v", JWTExpiration)
	}
}
