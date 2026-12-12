package handlers

import (
	"caravan/shared/pkg/middleware"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAPIKeyBusinessIDIgnoresClientParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextAPIKeyBusinessID, uint(42))
		c.Next()
	})
	r.GET("/categories", func(c *gin.Context) {
		// Verify middleware.GetAPIKeyBusinessID(c) ignores ?business_id=999
		c.JSON(http.StatusOK, gin.H{"resolved_business_id": middleware.GetAPIKeyBusinessID(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/categories?business_id=999", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", w.Code)
	}
	if body := w.Body.String(); body != `{"resolved_business_id":42}` {
		t.Fatalf("unexpected body %s; expected resolved_business_id=42 (ignoring ?business_id=999)", body)
	}
}
