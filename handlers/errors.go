// Package handlers provides common HTTP handler utilities.
package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/GunarsK-portfolio/portfolio-common/logger"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// uniqueViolation is PostgreSQL's unique_violation SQLSTATE.
const uniqueViolation = "23505"

// HandleRepositoryError responds 404 for a missing record, 409 for a unique violation naming its column, else 500.
func HandleRepositoryError(c *gin.Context, err error, notFoundMsg, internalMsg string) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": notFoundMsg})
		return
	}
	if msg, ok := duplicateMessage(err); ok {
		c.JSON(http.StatusConflict, gin.H{"error": msg})
		return
	}
	// Log internal errors with structured logging
	logger.GetLogger(c).Error("Repository error",
		"error", err,
		"message", internalMsg,
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
	)
	c.JSON(http.StatusInternalServerError, gin.H{"error": internalMsg})
}

// duplicateMessage names the taken column from the violation's detail, `Key (slug)=(x) already exists.`
func duplicateMessage(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != uniqueViolation {
		return "", false
	}
	rest, ok := strings.CutPrefix(pgErr.Detail, "Key (")
	column, _, found := strings.Cut(rest, ")=")
	if !ok || !found {
		return "already exists", true
	}
	return column + " already exists", true
}

// LogAndRespondError logs the error with context and responds with the given status code.
// Use this for non-repository errors (auth failures, validation errors, external service errors).
func LogAndRespondError(c *gin.Context, statusCode int, err error, userMsg string) {
	logger.GetLogger(c).Error(userMsg,
		"error", err,
		"status", statusCode,
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
	)
	c.JSON(statusCode, gin.H{"error": userMsg})
}

// RespondError responds with an error without logging (for expected errors like validation failures).
// Use this when the error is not exceptional and doesn't need logging (e.g., invalid input).
func RespondError(c *gin.Context, statusCode int, userMsg string) {
	c.JSON(statusCode, gin.H{"error": userMsg})
}
