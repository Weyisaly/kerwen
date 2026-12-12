package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPublicBusinessCategoriesInvalidIDReturnsUniform404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/businesses/:id/categories", ListPublicBusinessCategories)

	for _, id := range []string{"0", "abc", "-1"} {
		req := httptest.NewRequest(http.MethodGet, "/businesses/"+id+"/categories", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("id=%s: got status %d, want 404", id, w.Code)
		}
		if w.Body.String() != `{"error":{"code":"business_not_found","message":"business not found"}}` {
			t.Fatalf("id=%s: unexpected body %s", id, w.Body.String())
		}
	}
}
