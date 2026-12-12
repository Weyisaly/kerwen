package middleware

import (
	"caravan/auth"
	"caravan/pkg/database"
	"caravan/pkg/models/users"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	ContextUserID          = "userID"
	ContextActorUserID     = "actorUserID"
	ContextUserRole        = "userRole"
	ContextBusinessID      = "businessID"
	ContextAdminAccessRole = "adminAccessRole"
	ContextPermissions     = "permissions"

	RoleAdmin           = "admin"
	RoleBusiness        = "business"
	RoleBusinessCafe    = "business_cafe"
	RoleBusinessPharmacy = "business_pharmacy"
	RoleDelivery        = "delivery_agent"
	RoleUser            = "user"
	RoleEmployee        = "employee"
)

// RequireAuth validates the Bearer access token from the Authorization header.
// On success it stores userID, userRole, and optional permission claims.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization header missing or malformed"})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := auth.ValidateAccessToken(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired access token"})
			return
		}
		if claims.IssuedAt != nil && auth.IsTokenRevoked(claims.UserRole, claims.UserID, claims.IssuedAt.Time) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "session has been revoked"})
			return
		}

		c.Set(ContextActorUserID, claims.UserID)
		c.Set(ContextUserID, claims.UserID)
		c.Set(ContextUserRole, claims.UserRole)
		if len(claims.Permissions) > 0 {
			c.Set(ContextPermissions, claims.Permissions)
		}
		c.Next()
	}
}

// OptionalAuth parses a Bearer token when present without rejecting guests.
func OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header != "" && strings.HasPrefix(header, "Bearer ") {
			tokenStr := strings.TrimPrefix(header, "Bearer ")
			if claims, err := auth.ValidateAccessToken(tokenStr); err == nil {
				c.Set(ContextActorUserID, claims.UserID)
				c.Set(ContextUserID, claims.UserID)
				c.Set(ContextUserRole, claims.UserRole)
			}
		}
		c.Next()
	}
}

// RequireRole creates a middleware that only allows requests whose token role
// matches one of the provided roles. Must be used after RequireAuth.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}

	return func(c *gin.Context) {
		role, exists := c.Get(ContextUserRole)
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
			return
		}
		roleStr, ok := role.(string)
		if !ok || !allowed[roleStr] {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: insufficient role"})
			return
		}
		c.Next()
	}
}

// RequireBusinessCafe restricts access to active cafe/restaurant business accounts.
func RequireBusinessCafe() gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetUserRole(c) != RoleBusinessCafe {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: business_cafe role required"})
			return
		}

		var biz users.BusinessAccount
		if err := database.DB.
			Preload("BusinessCategory").
			Preload("BusinessType").
			Preload("Categories").
			First(&biz, GetUserID(c)).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "business cafe account not found"})
			return
		}
		if !biz.IsActiveStatus() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "business cafe account is not active"})
			return
		}
		if !auth.IsCafeBusiness(&biz) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
			return
		}
		c.Set(ContextBusinessID, biz.ID)
		c.Next()
	}
}

// RequireBusinessPharmacy restricts access to active pharmacy business accounts.
func RequireBusinessPharmacy() gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetUserRole(c) != RoleBusinessPharmacy {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: business_pharmacy role required"})
			return
		}

		var biz users.BusinessAccount
		if err := database.DB.
			Preload("BusinessCategory").
			Preload("BusinessType").
			Preload("Categories").
			First(&biz, GetUserID(c)).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "business pharmacy account not found"})
			return
		}
		if !biz.IsActiveStatus() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "business pharmacy account is not active"})
			return
		}
		if !auth.IsPharmacyBusiness(&biz) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
			return
		}
		c.Set(ContextBusinessID, biz.ID)
		c.Next()
	}
}

// GetBusinessID extracts the authenticated business ID from context.
func GetBusinessID(c *gin.Context) uint {
	val, _ := c.Get(ContextBusinessID)
	id, _ := val.(uint)
	return id
}

// RequireAdmin restricts access to currently active administrators.
// It loads the admin's active permissions from the database so permission
// changes and account deactivation take effect immediately.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get(ContextUserRole)
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
			return
		}
		roleValue, ok := role.(string)
		if !ok || roleValue != RoleAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "access denied: admin role required"})
			return
		}

		var admin users.Admin
		if err := database.DB.
			Preload("PermissionList", "is_active = ?", true).
			Select("id", "is_active", "access_role", "permissions").
			First(&admin, GetUserID(c)).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "administrator account not found"})
			return
		}
		if !admin.IsActive {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "administrator account is disabled"})
			return
		}

		c.Set(ContextAdminAccessRole, admin.AccessRole)
		c.Set(ContextPermissions, admin.EffectivePermissions())
		c.Next()
	}
}

// RequireSuperAdmin restricts access to administrators with the super_admin access role.
func RequireSuperAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetAdminAccessRole(c) == users.AdminRoleSuperAdmin {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": "access denied: super_admin role required",
		})
	}
}

// RequireAdminPermission requires at least one of the specified permission codes.
// Super admins (access_role == "super_admin") and admins holding "*" bypass all checks.
// Admins with no permissions are denied (403 Forbidden).
func RequireAdminPermission(required ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetAdminAccessRole(c) == users.AdminRoleSuperAdmin {
			c.Next()
			return
		}

		permissionsVal, exists := c.Get(ContextPermissions)
		if !exists {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":    "access denied: no permissions granted",
				"required": required,
			})
			return
		}

		userPerms, _ := permissionsVal.([]string)
		if len(userPerms) == 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":    "access denied: no permissions granted",
				"required": required,
			})
			return
		}

		permMap := make(map[string]bool, len(userPerms))
		for _, p := range userPerms {
			permMap[p] = true
		}
		if permMap["*"] {
			c.Next()
			return
		}

		for _, req := range required {
			if permMap[req] {
				c.Next()
				return
			}
			// Support module-level wildcard (e.g. "finance.*" grants "finance.read").
			if dot := strings.IndexByte(req, '.'); dot > 0 {
				if permMap[req[:dot]+".*"] {
					c.Next()
					return
				}
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error":    "access denied: insufficient permissions",
			"required": required,
		})
	}
}

// GetUserID extracts the authenticated user's ID from context.
func GetUserID(c *gin.Context) uint {
	val, _ := c.Get(ContextUserID)
	id, _ := val.(uint)
	return id
}

// GetUserRole extracts the authenticated user's role from context.
func GetUserRole(c *gin.Context) string {
	val, _ := c.Get(ContextUserRole)
	role, _ := val.(string)
	return role
}

// GetAdminAccessRole extracts the authenticated admin's access_role from context.
func GetAdminAccessRole(c *gin.Context) string {
	val, _ := c.Get(ContextAdminAccessRole)
	role, _ := val.(string)
	return role
}

// GetAdminPermissions extracts the authenticated admin's resolved permission codes from context.
func GetAdminPermissions(c *gin.Context) []string {
	val, _ := c.Get(ContextPermissions)
	perms, _ := val.([]string)
	return perms
}
