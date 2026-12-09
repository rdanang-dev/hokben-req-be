package errors

import "errors"

var (
	ErrNotFound           = errors.New("resource not found")
	ErrForbidden          = errors.New("forbidden")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrTokenInvalid       = errors.New("invalid or expired token")
	ErrTokenRevoked       = errors.New("token has been revoked")
	ErrConflict             = errors.New("resource already exists")
	ErrIdempotencyConflict  = errors.New("idempotency key reused with different request payload")
	ErrIdempotencyInFlight  = errors.New("request with this idempotency key is already in progress")
	ErrEmailTaken         = errors.New("email is already registered")
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidTransition  = errors.New("invalid transaction status transition")
	ErrSelfApproval       = errors.New("creator cannot approve or reject own transaction")
)
