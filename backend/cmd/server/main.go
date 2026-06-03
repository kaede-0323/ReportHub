package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"report-share/internal/config"
	"report-share/internal/database"
	"report-share/internal/handler"
	"report-share/internal/middleware"
	"report-share/internal/repository"
	"report-share/internal/service"
)

func main() {
	_ = godotenv.Load()
	// 1. 設定読み込み
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	ctx := context.Background()

	// 2. DB接続
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()

	// 3. マイグレーション実行
	log.Println("Running migrations...")
	m, err := migrate.New("file://db/migrations", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to create migrate instance: %v", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("failed to run migrations: %v", err)
	} else if errors.Is(err, migrate.ErrNoChange) {
		log.Println("No new migrations")
	} else {
		log.Println("Migrations applied")
	}

	// 4. 各サービス・ハンドラーを初期化
	queries := repository.New(pool)

	authSvc, err := service.NewAuthService(
		cfg.JWTSecret,
		filepath.Join(cfg.DomainDir, "kosen_domains.json"),
		filepath.Join(cfg.DomainDir, "university_domains.json"),
	)
	if err != nil {
		log.Fatalf("failed to create auth service: %v", err)
	}

	fileSvc := service.NewFileService(cfg.UploadDir)

	authHandler := handler.NewAuthHandler(queries, authSvc, cfg)
	reportHandler := handler.NewReportHandler(queries, fileSvc, cfg)

	// 5. 管理者アカウントの初期化
	if cfg.HasAdminCredentials() {
		adminEmail := strings.ToLower(cfg.AdminEmail)
		_, err := queries.GetUserByEmail(ctx, adminEmail)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				if !authSvc.IsSchoolEmail(adminEmail) {
					log.Fatalf("ADMIN_EMAIL %q is not a valid school email", adminEmail)
				}
				hashedPassword, err := authSvc.HashPassword(cfg.AdminPassword)
				if err != nil {
					log.Fatalf("failed to hash admin password: %v", err)
				}
				_, err = queries.CreateUser(ctx, repository.CreateUserParams{
					Lower:    adminEmail,
					Password: hashedPassword,
					IsAdmin:  true,
				})
				if err != nil {
					log.Fatalf("failed to create admin account: %v", err)
				}
				log.Printf("Admin account created: %s", adminEmail)
			} else {
				log.Fatalf("failed to get user by email: %v", err)
			}
		} else {
			log.Println("Admin account already exists")
		}
	}

	// 6. Gin ルーターのセットアップ
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.FrontendURL},
		AllowMethods:     []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	api := r.Group("/api")
	{
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/logout", middleware.AuthRequired(authSvc), authHandler.Logout)
			auth.GET("/me", middleware.AuthRequired(authSvc), authHandler.Me)
		}

		reports := api.Group("/reports", middleware.AuthRequired(authSvc))
		{
			reports.GET("", reportHandler.ListReports)
			reports.POST("", reportHandler.UploadReport)
			reports.GET("/:id/download", reportHandler.DownloadReport)
			reports.DELETE("/:id", reportHandler.DeleteReport)
		}
	}

	// 7. サーバー起動
	port := cfg.Port
	if port == "" {
		port = "8080"
	}
	log.Printf("Server starting on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
