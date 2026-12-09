package jwt_test

import (
	"testing"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAndValidateAccessToken(t *testing.T) {
	j := jwt.New(config.JWTConfig{
		Secret:        "super-secret-32-bytes-long-key-1234",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})

	uid := uuid.New()
	tid := uuid.New()
	rid := uuid.New()

	token, err := j.GenerateAccessToken(uid, tid, "staff@hokben.local", []uuid.UUID{rid}, []string{"staff"})
	require.NoError(t, err)
	assert.Less(t, len(token), 600, "compact JWT should remain small")

	claims, err := j.ValidateAccessToken(token)
	require.NoError(t, err)
	assert.Equal(t, uid, claims.UserID)
	assert.Equal(t, tid, claims.TenantID)
	assert.Equal(t, "staff@hokben.local", claims.Email)
	assert.Equal(t, []string{"staff"}, claims.Roles)
	assert.NotEmpty(t, claims.ID)
}

func TestRejectAlgNoneAndWrongSecret(t *testing.T) {
	j := jwt.New(config.JWTConfig{
		Secret:        "super-secret-32-bytes-long-key-1234",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})

	unsigned := gojwt.NewWithClaims(gojwt.SigningMethodNone, jwt.Claims{
		UserID:   uuid.New(),
		TenantID: uuid.New(),
		Email:    "attacker@evil.local",
	})
	tok, err := unsigned.SignedString(gojwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = j.ValidateAccessToken(tok)
	assert.Error(t, err, "alg=none must be rejected")

	other := jwt.New(config.JWTConfig{
		Secret:        "different-secret-32-bytes-long-key",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})
	otherTok, err := other.GenerateAccessToken(uuid.New(), uuid.New(), "a@b.com", nil, nil)
	require.NoError(t, err)

	_, err = j.ValidateAccessToken(otherTok)
	assert.Error(t, err, "wrong signature must be rejected")
}

func TestRejectExpiredToken(t *testing.T) {
	j := jwt.New(config.JWTConfig{
		Secret:        "super-secret-32-bytes-long-key-1234",
		AccessExpiry:  -1 * time.Second,
		RefreshExpiry: -1 * time.Second,
	})

	tok, err := j.GenerateAccessToken(uuid.New(), uuid.New(), "u@t.com", nil, nil)
	require.NoError(t, err)

	_, err = j.ValidateAccessToken(tok)
	assert.Error(t, err)
}
