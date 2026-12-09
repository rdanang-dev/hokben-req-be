package database

import (
	"fmt"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/pkg/discord"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func NewPostgres(cfg config.DBConfig, appEnv string, discordClient *discord.Client, slowThreshold time.Duration) (*gorm.DB, error) {
	gormLog := &GormSlogLogger{
		LogQuery:      appEnv == "development",
		SlowThreshold: slowThreshold,
		DiscordClient: discordClient,
	}

	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		Logger: gormLog,
	})
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("postgres sql.DB: %w", err)
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	return db, nil
}

// Keep reference to redis package clean
var _ = redis.Nil
