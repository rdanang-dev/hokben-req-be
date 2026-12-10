package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
)

type AlertPayload struct {
	Level      string // PANIC, CRITICAL, SLOW
	Title      string
	Endpoint   string
	Method     string
	StatusCode int
	Latency    time.Duration
	QueryType  string
	QuerySQL   string
	Caller     string
	ErrorMsg   string
	StackTrace string
	UserID     string
	ClientIP   string
}

type Client struct {
	cfg        config.DiscordConfig
	env        string
	httpClient *http.Client
	mu         sync.Mutex
	lastSent   map[string]time.Time
}

func NewClient(cfg config.DiscordConfig, env string) *Client {
	return &Client{
		cfg:        cfg,
		env:        env,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		lastSent:   make(map[string]time.Time),
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.cfg.Enabled && c.cfg.WebhookURL != ""
}

// SendAlertAsync dispatches a Discord webhook alert without blocking the request path.
func (c *Client) SendAlertAsync(p AlertPayload) {
	if !c.Enabled() {
		return
	}

	dedupKey := fmt.Sprintf("%s:%s:%s:%d", p.Level, p.Endpoint, p.QueryType, p.StatusCode)
	c.mu.Lock()
	if prev, ok := c.lastSent[dedupKey]; ok && c.cfg.Cooldown > 0 && time.Since(prev) < c.cfg.Cooldown {
		c.mu.Unlock()
		return
	}
	c.lastSent[dedupKey] = time.Now()
	c.mu.Unlock()

	go func() {
		_ = c.SendSync(p)
	}()
}

// SendSync sends the formatted Discord embed synchronously (used in tests and workers).
func (c *Client) SendSync(p AlertPayload) error {
	if !c.Enabled() {
		return nil
	}

	color := 0xE11D48 // red for PANIC/CRITICAL
	if p.Level == "SLOW" {
		color = 0xF59E0B // amber for SLOW query/endpoint
	}

	var fields []map[string]interface{}
	fields = append(fields, map[string]interface{}{"name": "Env", "value": c.env, "inline": true})
	if p.Method != "" || p.Endpoint != "" {
		fields = append(fields, map[string]interface{}{
			"name":   "Endpoint",
			"value":  fmt.Sprintf("`%s %s`", p.Method, p.Endpoint),
			"inline": true,
		})
	}
	if p.StatusCode > 0 {
		fields = append(fields, map[string]interface{}{
			"name":   "Status",
			"value":  fmt.Sprintf("%d", p.StatusCode),
			"inline": true,
		})
	}
	if p.Latency > 0 {
		fields = append(fields, map[string]interface{}{
			"name":   "Latency",
			"value":  p.Latency.Round(time.Millisecond).String(),
			"inline": true,
		})
	}
	if p.QuerySQL != "" {
		sqlText := p.QuerySQL
		if len(sqlText) > 400 {
			sqlText = sqlText[:400] + "..."
		}
		fields = append(fields, map[string]interface{}{
			"name":  fmt.Sprintf("SQL (%s)", p.QueryType),
			"value": "```sql\n" + sqlText + "\n```",
		})
	}
	if p.ErrorMsg != "" {
		errText := p.ErrorMsg
		if len(errText) > 500 {
			errText = errText[:500] + "..."
		}
		fields = append(fields, map[string]interface{}{
			"name":  "Error",
			"value": "```text\n" + errText + "\n```",
		})
	}
	if p.Caller != "" {
		fields = append(fields, map[string]interface{}{"name": "Caller", "value": "`" + p.Caller + "`"})
	}

	body := map[string]interface{}{
		"embeds": []map[string]interface{}{
			{
				"title":     fmt.Sprintf("[%s] %s", p.Level, p.Title),
				"color":     color,
				"fields":    fields,
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			},
		},
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, c.cfg.WebhookURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return nil
}

func FindAppCaller(skip int) string {
	for i := skip; i < skip+12; i++ {
		_, file, line, ok := runtime.Caller(i)
		if !ok {
			break
		}
		if strings.Contains(file, "hokben-req-backend") &&
			!strings.Contains(file, "discord") &&
			!strings.Contains(file, "gorm_logger") {
			return fmt.Sprintf("%s:%d", file, line)
		}
	}
	return "unknown"
}
