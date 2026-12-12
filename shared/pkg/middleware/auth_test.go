package middleware

import (
	"caravan/shared/pkg/models/users"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func performPermissionCheck(accessRole string, perms []string, required ...string) int {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(ContextAdminAccessRole, accessRole)
		c.Set(ContextPermissions, perms)
		c.Next()
	})
	r.GET("/test", RequireAdminPermission(required...), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestRequireAdminPermission(t *testing.T) {
	tests := []struct {
		name       string
		accessRole string
		perms      []string
		required   []string
		wantCode   int
	}{
		{
			name:       "super_admin bypasses all permission checks",
			accessRole: users.AdminRoleSuperAdmin,
			perms:      nil,
			required:   []string{"finance.approve", "admins.delete"},
			wantCode:   http.StatusOK,
		},
		{
			name:       "wildcard permission grants access",
			accessRole: users.AdminRoleAdmin,
			perms:      []string{"*"},
			required:   []string{"system.update"},
			wantCode:   http.StatusOK,
		},
		{
			name:       "finance_manager can access finance",
			accessRole: users.AdminRoleFinanceManager,
			perms:      []string{"finance.read", "finance.update"},
			required:   []string{"finance.read"},
			wantCode:   http.StatusOK,
		},
		{
			name:       "finance_manager cannot access orders",
			accessRole: users.AdminRoleFinanceManager,
			perms:      []string{"finance.read", "finance.update"},
			required:   []string{"orders.read"},
			wantCode:   http.StatusForbidden,
		},
		{
			name:       "finance_manager cannot access admins",
			accessRole: users.AdminRoleFinanceManager,
			perms:      []string{"finance.read", "finance.update"},
			required:   []string{"admins.read"},
			wantCode:   http.StatusForbidden,
		},
		{
			name:       "admin with empty permissions is denied",
			accessRole: users.AdminRoleAdmin,
			perms:      []string{},
			required:   []string{"finance.read"},
			wantCode:   http.StatusForbidden,
		},
		{
			name:       "module wildcard grants matching module permission",
			accessRole: users.AdminRoleFinanceManager,
			perms:      []string{"finance.*"},
			required:   []string{"finance.approve"},
			wantCode:   http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := performPermissionCheck(tc.accessRole, tc.perms, tc.required...)
			if got != tc.wantCode {
				t.Fatalf("got status %d, want %d", got, tc.wantCode)
			}
		})
	}
}
