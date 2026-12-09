package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/pkg/discord"
	"github.com/gin-gonic/gin"
)

// DiscordRecovery recovers from panics, fires a Discord alert, and returns safe 500 JSON.
func DiscordRecovery(client *discord.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				stack := string(debug.Stack())
				errStr := fmt.Sprintf("%v", r)

				var userIDStr string
				if u, exists := c.Get("userID"); exists && u != nil {
					userIDStr = fmt.Sprintf("%v", u)
				}

				if client != nil {
					client.SendAlertAsync(discord.AlertPayload{
						Level:      "PANIC",
						Title:      fmt.Sprintf("Unhandled Panic: %s", errStr),
						Endpoint:   c.Request.URL.Path,
						Method:     c.Request.Method,
						StatusCode: http.StatusInternalServerError,
						Caller:     discord.FindAppCaller(3),
						ErrorMsg:   errStr,
						StackTrace: stack,
						UserID:     userIDStr,
						ClientIP:   c.ClientIP(),
					})
				}

				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"success":     false,
					"status_code": http.StatusInternalServerError,
					"message":     "Internal server error",
				})
			}
		}()
		c.Next()
	}
}

// DiscordHTTPObserver alerts Discord on HTTP >= 500 errors and slow endpoints.
func DiscordHTTPObserver(cfg config.DiscordConfig, client *discord.Client) gin.HandlerFunc {
	slowThreshold := cfg.SlowEndpointThreshold
	if slowThreshold <= 0 {
		slowThreshold = 2 * time.Second
	}

	return func(c *gin.Context) {
		if !cfg.Enabled || client == nil {
			c.Next()
			return
		}

		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		latency := time.Since(start)

		var userIDStr string
		if u, exists := c.Get("userID"); exists && u != nil {
			userIDStr = fmt.Sprintf("%v", u)
		}

		if status >= 500 {
			if errors.Is(c.Request.Context().Err(), context.Canceled) {
				return
			}
			var errMsgs []string
			for _, e := range c.Errors {
				errMsgs = append(errMsgs, e.Error())
			}
			errSummary := strings.Join(errMsgs, "; ")
			if errSummary == "" {
				errSummary = fmt.Sprintf("HTTP %d error returned", status)
			}

			client.SendAlertAsync(discord.AlertPayload{
				Level:      "CRITICAL",
				Title:      fmt.Sprintf("HTTP %d Error on %s", status, c.Request.URL.Path),
				Endpoint:   c.Request.URL.Path,
				Method:     c.Request.Method,
				StatusCode: status,
				Latency:    latency,
				Caller:     discord.FindAppCaller(3),
				ErrorMsg:   errSummary,
				UserID:     userIDStr,
				ClientIP:   c.ClientIP(),
			})
			return
		}

		if latency >= slowThreshold {
			client.SendAlertAsync(discord.AlertPayload{
				Level:      "SLOW",
				Title:      fmt.Sprintf("Slow Endpoint: %s %s (%s)", c.Request.Method, c.Request.URL.Path, latency.Round(time.Millisecond)),
				Endpoint:   c.Request.URL.Path,
				Method:     c.Request.Method,
				StatusCode: status,
				Latency:    latency,
				Caller:     discord.FindAppCaller(3),
				ErrorMsg:   fmt.Sprintf("Endpoint took %s (threshold: %s)", latency, slowThreshold),
				UserID:     userIDStr,
				ClientIP:   c.ClientIP(),
			})
		}
	}
}
