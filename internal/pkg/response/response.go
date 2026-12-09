package response

import (
	"context"
	"errors"
	"net/http"

	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/gin-gonic/gin"
)

type Response struct {
	Success    bool        `json:"success"`
	StatusCode int         `json:"status_code"`
	Message    string      `json:"message"`
	Data       interface{} `json:"data,omitempty"`
	Error      interface{} `json:"error,omitempty"`
}

type Meta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

type PaginatedResponse struct {
	Response
	Meta *Meta `json:"meta"`
}

func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Success:    true,
		StatusCode: http.StatusOK,
		Message:    "Success",
		Data:       data,
	})
}

func Created(c *gin.Context, data interface{}) {
	c.JSON(http.StatusCreated, Response{
		Success:    true,
		StatusCode: http.StatusCreated,
		Message:    "Created",
		Data:       data,
	})
}

func WithMessage(c *gin.Context, status int, message string) {
	c.JSON(status, Response{
		Success:    status < 400,
		StatusCode: status,
		Message:    message,
	})
}

func WithPagination(c *gin.Context, data interface{}, page, perPage int, total int64) {
	totalPages := 0
	if perPage > 0 {
		totalPages = int(total) / perPage
		if int(total)%perPage > 0 {
			totalPages++
		}
	}
	c.JSON(http.StatusOK, PaginatedResponse{
		Response: Response{
			Success:    true,
			StatusCode: http.StatusOK,
			Message:    "Success",
			Data:       data,
		},
		Meta: &Meta{
			Page:       page,
			PerPage:    perPage,
			Total:      total,
			TotalPages: totalPages,
		},
	})
}

func BadRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, Response{
		Success:    false,
		StatusCode: http.StatusBadRequest,
		Message:    message,
	})
}

func ValidationError(c *gin.Context, errs interface{}) {
	c.JSON(http.StatusUnprocessableEntity, Response{
		Success:    false,
		StatusCode: http.StatusUnprocessableEntity,
		Message:    "Validation error",
		Error:      errs,
	})
}

func Unauthorized(c *gin.Context, message string) {
	if message == "" {
		message = "Unauthorized"
	}
	c.JSON(http.StatusUnauthorized, Response{
		Success:    false,
		StatusCode: http.StatusUnauthorized,
		Message:    message,
	})
}

func Forbidden(c *gin.Context, message string) {
	if message == "" {
		message = "Forbidden"
	}
	c.JSON(http.StatusForbidden, Response{
		Success:    false,
		StatusCode: http.StatusForbidden,
		Message:    message,
	})
}

func NotFound(c *gin.Context, message string) {
	if message == "" {
		message = "Not found"
	}
	c.JSON(http.StatusNotFound, Response{
		Success:    false,
		StatusCode: http.StatusNotFound,
		Message:    message,
	})
}

func TooManyRequests(c *gin.Context, message string) {
	if message == "" {
		message = "Too many requests"
	}
	c.JSON(http.StatusTooManyRequests, Response{
		Success:    false,
		StatusCode: http.StatusTooManyRequests,
		Message:    message,
	})
}

func InternalError(c *gin.Context, message string) {
	if c.Request.Context().Err() != nil {
		c.Abort()
		return
	}
	if message == "" {
		message = "Internal server error"
	}
	c.JSON(http.StatusInternalServerError, Response{
		Success:    false,
		StatusCode: http.StatusInternalServerError,
		Message:    message,
	})
}

func MapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(c.Request.Context().Err(), context.Canceled):
		c.Abort()
	case errors.Is(err, apperrors.ErrNotFound):
		NotFound(c, err.Error())
	case errors.Is(err, apperrors.ErrForbidden), errors.Is(err, apperrors.ErrSelfApproval):
		Forbidden(c, err.Error())
	case errors.Is(err, apperrors.ErrUnauthorized),
		errors.Is(err, apperrors.ErrInvalidCredentials),
		errors.Is(err, apperrors.ErrTokenInvalid),
		errors.Is(err, apperrors.ErrTokenRevoked):
		Unauthorized(c, err.Error())
	case errors.Is(err, apperrors.ErrConflict),
		errors.Is(err, apperrors.ErrEmailTaken),
		errors.Is(err, apperrors.ErrIdempotencyConflict),
		errors.Is(err, apperrors.ErrIdempotencyInFlight):
		WithMessage(c, http.StatusConflict, err.Error())
	case errors.Is(err, apperrors.ErrInvalidInput), errors.Is(err, apperrors.ErrInvalidTransition):
		BadRequest(c, err.Error())
	default:
		InternalError(c, "Internal server error")
	}
}
