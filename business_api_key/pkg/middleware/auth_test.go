package middleware

import (
	"caravan/pkg/models/users"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

func performAPIKeyScopeCheck(scopes []string, required ...string) int {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(ContextAPIKey, &users.APIKey{
			BusinessID: 42,
			Scopes:     datatypes.NewJSONType(scopes),
		})
		c.Set(ContextAPIKeyBusinessID, uint(42))
		c.Next()
	})
	r.GET("/test", RequireAPIKeyScope(required...), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestRequireAPIKeyScope(t *testing.T) {
	tests := []struct {
		name     string
		scopes   []string
		required []string
		wantCode int
	}{
		{
			name:     "wildcard grants all scopes",
			scopes:   []string{"*"},
			required: []string{"orders.write"},
			wantCode: http.StatusOK,
		},
		{
			name:     "exact scope grants access",
			scopes:   []string{"products.read", "branches.read"},
			required: []string{"products.read"},
			wantCode: http.StatusOK,
		},
		{
			name:     "module wildcard grants matching scope",
			scopes:   []string{"products.*"},
			required: []string{"products.read"},
			wantCode: http.StatusOK,
		},
		{
			name:     "missing scope is forbidden",
			scopes:   []string{"products.read"},
			required: []string{"orders.read"},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "empty scopes is forbidden",
			scopes:   []string{},
			required: []string{"products.read"},
			wantCode: http.StatusForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := performAPIKeyScopeCheck(tc.scopes, tc.required...); got != tc.wantCode {
				t.Fatalf("got status %d, want %d", got, tc.wantCode)
			}
		})
	}
}
