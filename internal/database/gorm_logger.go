package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/pkg/discord"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// GormSlogLogger bridges GORM SQL execution to slog and alerts Discord on slow queries.
type GormSlogLogger struct {
	LogQuery      bool
	SlowThreshold time.Duration
	DiscordClient *discord.Client
}

func (l *GormSlogLogger) LogMode(_ gormlogger.LogLevel) gormlogger.Interface {
	return l
}

func (l *GormSlogLogger) Info(_ context.Context, msg string, data ...any) {
	slog.Info(fmt.Sprintf(msg, data...))
}

func (l *GormSlogLogger) Warn(_ context.Context, msg string, data ...any) {
	slog.Warn(fmt.Sprintf(msg, data...))
}

func (l *GormSlogLogger) Error(_ context.Context, msg string, data ...any) {
	slog.Error(fmt.Sprintf(msg, data...))
}

func (l *GormSlogLogger) Trace(_ context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	sql, rows := fc()

	if l.LogQuery {
		cleanSQL := strings.TrimSpace(sql)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("db_query", "sql", cleanSQL, "elapsed_ms", elapsed.Milliseconds(), "rows", rows, "error", err)
		} else {
			slog.Debug("db_query", "sql", cleanSQL, "elapsed_ms", elapsed.Milliseconds(), "rows", rows)
		}
	}

	threshold := l.SlowThreshold
	if threshold <= 0 {
		threshold = 500 * time.Millisecond
	}

	if elapsed >= threshold {
		op := detectSQLOperation(sql)
		slog.Warn("slow_query_detected", "op", op, "elapsed_ms", elapsed.Milliseconds(), "threshold_ms", threshold.Milliseconds())
		if l.DiscordClient != nil {
			l.DiscordClient.SendAlertAsync(discord.AlertPayload{
				Level:     "SLOW",
				Title:     fmt.Sprintf("Slow Query Detected (%s)", elapsed.Round(time.Millisecond)),
				Latency:   elapsed,
				QueryType: op,
				QuerySQL:  sql,
				Caller:    discord.FindAppCaller(4),
				ErrorMsg:  fmt.Sprintf("Query took %s (threshold: %s)", elapsed, threshold),
			})
		}
	}
}

func detectSQLOperation(sql string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(sql))
	switch {
	case strings.HasPrefix(trimmed, "INSERT"):
		return "INSERT"
	case strings.HasPrefix(trimmed, "UPDATE"):
		return "UPDATE"
	case strings.HasPrefix(trimmed, "SELECT"):
		return "SELECT"
	case strings.HasPrefix(trimmed, "DELETE"):
		return "DELETE"
	default:
		return "QUERY"
	}
}
