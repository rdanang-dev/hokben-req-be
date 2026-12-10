package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/art3mis/hokben-req-backend/docs"
	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/database"
	"github.com/art3mis/hokben-req-backend/internal/handler"
	"github.com/art3mis/hokben-req-backend/internal/middleware"
	"github.com/art3mis/hokben-req-backend/internal/pkg/discord"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/art3mis/hokben-req-backend/internal/seeder"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func main() {
	seedOnly := flag.Bool("seed-only", false, "run database seeder and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	discordClient := discord.NewClient(cfg.Discord, cfg.AppEnv)

	db, err := database.NewPostgres(cfg.DB, cfg.AppEnv, discordClient, cfg.Discord.SlowQueryThreshold)
	if err != nil {
		slog.Error("failed to connect postgres", "error", err)
		os.Exit(1)
	}

	if *seedOnly {
		if err := seeder.Seed(context.Background(), db, cfg.BcryptCost); err != nil {
			slog.Error("seeder failed", "error", err)
			os.Exit(1)
		}
		slog.Info("database seeded successfully")
		return
	}

	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		slog.Error("failed to connect redis", "error", err)
		os.Exit(1)
	}

	if os.Getenv("SEED_ON_STARTUP") == "true" {
		if err := seeder.Seed(context.Background(), db, cfg.BcryptCost); err != nil {
			slog.Warn("seeder warning", "error", err)
		}
	}

	router := SetupRouter(cfg, db, rdb, discordClient)

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("starting server", "port", cfg.AppPort, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func SetupRouter(cfg *config.Config, db *gorm.DB, rdb *redis.Client, discordClient ...*discord.Client) *gin.Engine {
	var dc *discord.Client
	if len(discordClient) > 0 {
		dc = discordClient[0]
	}

	userRepo := repository.NewUserRepository(db)
	roleRepo := repository.NewRoleRepository(db)
	txRepo := repository.NewTransactionRepository(db)
	auditRepo := repository.NewAuditLogRepository(db)

	jwtUtil := jwt.New(cfg.JWT)
	authzSvc := service.NewAuthorizationService(roleRepo, rdb)
	auditSvc := service.NewAuditLogService(auditRepo)
	authSvc := service.NewAuthService(userRepo, roleRepo, authzSvc, auditSvc, jwtUtil, rdb, cfg.BcryptCost)
	txSvc := service.NewTransactionService(txRepo, userRepo, auditSvc)

	healthH := handler.NewHealthHandler(db, rdb)
	authH := handler.NewAuthHandler(authSvc, authzSvc)
	txH := handler.NewTransactionHandler(txSvc)
	auditH := handler.NewAuditLogHandler(auditSvc)

	r := gin.New()
	r.Use(middleware.DiscordRecovery(dc))
	r.Use(middleware.DiscordHTTPObserver(cfg.Discord, dc))
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.SecurityHeadersMiddleware())
	r.Use(middleware.CORSMiddleware(cfg.CORSAllowedOrigins))
	r.Use(middleware.LimitBodyMiddleware(1 << 20))

	r.GET("/health", healthH.Check)

	r.GET("/swagger.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml", docs.SwaggerYAML)
	})
	r.GET("/swagger", func(c *gin.Context) {
		c.Header("Content-Security-Policy", "default-src 'self' https://cdn.jsdelivr.net 'unsafe-inline'")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title>HokBen Transaction & Audit API — Swagger</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({ url: "/swagger.yaml", dom_id: "#swagger-ui", deepLinking: true, presets: [SwaggerUIBundle.presets.apis], layout: "BaseLayout" });
  </script>
</body>
</html>`))
	})

	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("/auth")
		auth.Use(func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			c.Next()
		})
		{
			auth.POST("/register",
				middleware.RedisRateLimitMiddleware(rdb, "register", 3, cfg.RateLimitWindow, nil),
				authH.Register,
			)
			auth.POST("/login",
				middleware.RedisRateLimitMiddleware(rdb, "login", cfg.RateLimitLogin, cfg.RateLimitWindow, nil),
				authH.Login,
			)
			auth.POST("/refresh",
				middleware.RedisRateLimitMiddleware(rdb, "refresh", 10, cfg.RateLimitWindow, nil),
				authH.RefreshToken,
			)
		}

		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware(jwtUtil, rdb, authzSvc))
		{
			protected.POST("/auth/logout", authH.Logout)
			protected.GET("/auth/me", authH.Me)
			protected.GET("/users",
				middleware.RequirePermission(authzSvc, "user.read"),
				authH.ListUsers,
			)
			protected.GET("/tenants",
				middleware.RequirePermission(authzSvc, "transaction.read"),
				txH.ListTenants,
			)
			protected.POST("/authz/flush",
				middleware.RequirePermission(authzSvc, "role.manage"),
				authH.FlushAuthz,
			)

			txs := protected.Group("/transactions")
			{
				txs.GET("", middleware.RequirePermission(authzSvc, "transaction.read"), txH.List)
				txs.GET("/summary", middleware.RequirePermission(authzSvc, "transaction.read"), txH.Summary)
				txs.GET("/:id", middleware.RequirePermission(authzSvc, "transaction.read"), txH.GetByID)
				txs.POST("",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.create"),
					middleware.IdempotencyMiddleware(rdb, 24*time.Hour),
					txH.Create,
				)
				txs.PUT("/:id",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.update"),
					txH.Update,
				)
				txs.POST("/:id/submit",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.create"),
					middleware.IdempotencyMiddleware(rdb, 24*time.Hour),
					txH.Submit,
				)
				txs.POST("/:id/approve",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.approve"),
					middleware.IdempotencyMiddleware(rdb, 24*time.Hour),
					txH.Approve,
				)
				txs.POST("/:id/reject",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.approve"),
					middleware.IdempotencyMiddleware(rdb, 24*time.Hour),
					txH.Reject,
				)
				txs.POST("/:id/cancel",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.update"),
					middleware.IdempotencyMiddleware(rdb, 24*time.Hour),
					txH.Cancel,
				)
				txs.DELETE("/:id",
					middleware.RedisRateLimitMiddleware(rdb, "tx_write", 30, time.Minute, userKey),
					middleware.RequirePermission(authzSvc, "transaction.delete"),
					txH.Delete,
				)
			}

			audits := protected.Group("/audit-logs")
			audits.Use(middleware.RequirePermission(authzSvc, "audit.read"))
			{
				audits.GET("", auditH.List)
				audits.GET("/summary", auditH.Summary)
				audits.GET("/:id", auditH.GetByID)
			}
		}
	}

	return r
}

func userKey(c *gin.Context) string {
	if uid, ok := c.Get("userID"); ok {
		return uid.(interface{ String() string }).String()
	}
	return c.ClientIP()
}
