package errx

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

const unexpectedErrorMsg = "Unexpected error occurred, please contact delbertbeta@live.com for help"

type AppError struct {
	HTTPStatus int
	Code       int
	Message    string
	ExtraInfo  string
	Cause      error
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	if e.ExtraInfo != "" {
		return e.Message + " (" + e.ExtraInfo + ")"
	}
	return e.Message
}

func (e *AppError) WithExtra(extra string) *AppError {
	cp := *e
	cp.ExtraInfo = extra
	return &cp
}

func (e *AppError) WithCause(err error) *AppError {
	cp := *e
	cp.Cause = err
	return &cp
}

var (
	ErrInternal       = &AppError{HTTPStatus: http.StatusInternalServerError, Code: -1, Message: unexpectedErrorMsg}
	ErrNotLogin       = &AppError{HTTPStatus: http.StatusUnauthorized, Code: -2, Message: "Login required"}
	ErrInvalidAPIKey  = &AppError{HTTPStatus: http.StatusUnauthorized, Code: -3, Message: "Invalid, expired, or revoked API key"}
	ErrImageNotSupport = &AppError{HTTPStatus: http.StatusUnsupportedMediaType, Code: 1001, Message: "This imageType is not supported"}
	ErrInvalidParams  = &AppError{HTTPStatus: http.StatusBadRequest, Code: 1002, Message: "Invalid params"}
	ErrImageNotFound  = &AppError{HTTPStatus: http.StatusNotFound, Code: 1003, Message: "Requested image is not found"}
	ErrImageNotUpload = &AppError{HTTPStatus: http.StatusForbidden, Code: 1004, Message: "Requested image is not uploaded"}
	ErrAlbumNotFound  = &AppError{HTTPStatus: http.StatusNotFound, Code: 1005, Message: "Requested album is not found"}
	ErrForbidden      = &AppError{HTTPStatus: http.StatusForbidden, Code: 1006, Message: "Insufficient API key scope"}
	ErrAPIKeyNotFound = &AppError{HTTPStatus: http.StatusNotFound, Code: 1007, Message: "Requested API key is not found"}
	ErrDB             = &AppError{HTTPStatus: http.StatusInternalServerError, Code: 3001, Message: unexpectedErrorMsg}
	ErrS3             = &AppError{HTTPStatus: http.StatusInternalServerError, Code: 4001, Message: unexpectedErrorMsg}
)

// OK writes { "code": 0, "data": data } with HTTP 200.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": data,
	})
}

// Fail writes { "code": err.Code, "data": { "msg": err.Message } } preserving legacy brando-node contract.
func Fail(c *gin.Context, err *AppError) {
	if err == nil {
		err = ErrInternal
	}
	attrs := []any{"code", err.Code, "status", err.HTTPStatus, "path", c.Request.URL.Path}
	if err.ExtraInfo != "" {
		attrs = append(attrs, "extra", err.ExtraInfo)
	}
	if err.Cause != nil {
		attrs = append(attrs, "cause", err.Cause.Error())
	}
	if err.HTTPStatus >= 500 {
		slog.Error("request failed", attrs...)
	} else {
		slog.Warn("request rejected", attrs...)
	}
	c.JSON(err.HTTPStatus, gin.H{
		"code": err.Code,
		"data": gin.H{
			"msg": err.Message,
		},
	})
}
