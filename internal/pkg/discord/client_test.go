package discord_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/pkg/discord"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiscordClient_SendSync(t *testing.T) {
	var received map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &received)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := discord.NewClient(config.DiscordConfig{
		Enabled:    true,
		WebhookURL: srv.URL,
		Cooldown:   time.Second,
	}, "test")

	err := client.SendSync(discord.AlertPayload{
		Level:     "SLOW",
		Title:     "Slow Query Detected (750ms)",
		Latency:   750 * time.Millisecond,
		QueryType: "SELECT",
		QuerySQL:  "SELECT * FROM transactions WHERE tenant_id = $1",
	})
	require.NoError(t, err)
	embeds, ok := received["embeds"].([]interface{})
	require.True(t, ok)
	require.Len(t, embeds, 1)
	first := embeds[0].(map[string]interface{})
	assert.Contains(t, first["title"], "[SLOW]")
}
