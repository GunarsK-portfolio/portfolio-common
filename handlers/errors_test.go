package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func TestHandleRepositoryError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{"record not found", gorm.ErrRecordNotFound, http.StatusNotFound, "project not found"},
		{
			"unique violation names its column",
			&pgconn.PgError{Code: "23505", Detail: "Key (slug)=(portfolio) already exists."},
			http.StatusConflict, "slug already exists",
		},
		{
			"wrapped unique violation",
			fmt.Errorf("create: %w", &pgconn.PgError{Code: "23505", Detail: "Key (title)=(Portfolio) already exists."}),
			http.StatusConflict, "title already exists",
		},
		{
			"unique violation without a detail",
			&pgconn.PgError{Code: "23505"},
			http.StatusConflict, "already exists",
		},
		{
			"other database error",
			&pgconn.PgError{Code: "23503", Detail: "Key (skill_id)=(9) is not present in table \"skills\"."},
			http.StatusInternalServerError, "failed to save project",
		},
		{"any other error", errors.New("connection reset"), http.StatusInternalServerError, "failed to save project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/projects", nil)

			HandleRepositoryError(c, tt.err, "project not found", "failed to save project")

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["error"] != tt.wantError {
				t.Errorf("error = %q, want %q", body["error"], tt.wantError)
			}
		})
	}
}
