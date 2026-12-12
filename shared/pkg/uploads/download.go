package uploads

import (
	"net/http"
	"os"
	"strings"

	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/feedback"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
)

// Download serves one stored object. The storage directory itself is not mounted.
func Download(c *gin.Context) {
	rel := strings.TrimPrefix(c.Param("rel"), "/")
	if rel == "" || strings.Contains(rel, "\\") || strings.ContainsAny(rel, "%_?") {
		c.Status(http.StatusNotFound)
		return
	}
	role, userID := bearer(c)
	switch {
	case utils.UploadPrivatePrefix(rel):
		if role == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authorization header missing or malformed"})
			return
		}
		if !owns(role, userID, rel) {
			c.Status(http.StatusNotFound)
			return
		}
	case !utils.UploadPublicPrefix(rel):
		c.Status(http.StatusNotFound)
		return
	}
	path, contentType, err := utils.ResolveStored("/uploads/" + rel)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'")
	c.Header("Content-Disposition", "inline; filename=\""+info.Name()+"\"")
	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "private, max-age=3600")
	http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), file)
}

func bearer(c *gin.Context) (string, uint) {
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return "", 0
	}
	claims, err := auth.ValidateAccessToken(strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		return "", 0
	}
	return claims.UserRole, claims.UserID
}

func owns(role string, userID uint, rel string) bool {
	if role == middleware.RoleAdmin {
		return true
	}
	if database.DB == nil || userID == 0 {
		return false
	}
	stored := "/uploads/" + rel
	switch {
	case strings.HasPrefix(rel, "drivers/documents/") || strings.HasPrefix(rel, "drivers/checklist/"):
		if role == middleware.RoleDelivery {
			return count(&users.DeliveryAgent{}, "id = ? AND (id_card_image = ? OR license_image = ? OR driving_license_image = ? OR checklist_photo = ?)",
				userID, stored, stored, stored, stored) > 0
		}
		return logistics(role, userID)
	case strings.HasPrefix(rel, "drivers/proof/") || strings.HasPrefix(rel, "drivers/fail/"):
		return ownsProof(role, userID, stored)
	case strings.HasPrefix(rel, "claims/"):
		return ownsClaim(role, userID, stored)
	case strings.HasPrefix(rel, "feedback/"):
		if role == middleware.RoleAdmin {
			return true
		}
		return count(&feedback.PlatformFeedback{}, "user_id = ? AND attachments::text LIKE ?", userID, "%"+stored+"%") > 0
	default:
		return false
	}
}

func ownsProof(role string, userID uint, stored string) bool {
	query := database.DB.Model(&delivery.DeliveryCall{}).Where(
		"pickup_proof_photo = ? OR delivery_proof_photo = ? OR fail_photo = ?", stored, stored, stored)
	switch role {
	case middleware.RoleDelivery:
		query = query.Where("driver_id = ?", userID)
	case middleware.RoleUser:
		query = query.Where("customer_id = ?", userID)
	case middleware.RoleBusiness, middleware.RoleEmployee:
		biz := businessID(role, userID)
		query = query.Where("business_id = ? OR logistics_business_id = ?", biz, biz)
	default:
		return false
	}
	var n int64
	if err := query.Count(&n).Error; err != nil || n > 0 {
		return n > 0
	}
	orderQuery := database.DB.Model(&orders.Order{}).Where("courier_proof_photo = ?", stored)
	switch role {
	case middleware.RoleDelivery:
		orderQuery = orderQuery.Where("delivery_agent_id = ?", userID)
	case middleware.RoleUser:
		orderQuery = orderQuery.Where("customer_id = ?", userID)
	case middleware.RoleBusiness, middleware.RoleEmployee:
		orderQuery = orderQuery.Where("business_id = ?", businessID(role, userID))
	}
	n = 0
	_ = orderQuery.Count(&n).Error
	return n > 0
}

func ownsClaim(role string, userID uint, stored string) bool {
	var claim orders.OrderClaim
	if err := database.DB.Where("photo_url = ?", stored).First(&claim).Error; err != nil {
		return false
	}
	switch role {
	case middleware.RoleUser:
		return claim.CustomerID == userID
	case middleware.RoleBusiness, middleware.RoleEmployee:
		var order orders.Order
		if err := database.DB.Select("business_id").First(&order, claim.OrderID).Error; err != nil {
			return false
		}
		return order.BusinessID == businessID(role, userID)
	default:
		return false
	}
}

func businessID(role string, userID uint) uint {
	if role == middleware.RoleBusiness {
		return userID
	}
	if role != middleware.RoleEmployee {
		return 0
	}
	var employee users.BusinessEmployee
	if err := database.DB.Select("business_id").First(&employee, userID).Error; err != nil {
		return 0
	}
	return employee.BusinessID
}

func logistics(role string, userID uint) bool {
	if role != middleware.RoleBusiness {
		return false
	}
	var business users.BusinessAccount
	if err := database.DB.Select("is_logistics").First(&business, userID).Error; err != nil {
		return false
	}
	return business.IsLogistics
}

func count(model any, query string, args ...any) int64 {
	var n int64
	_ = database.DB.Model(model).Where(query, args...).Count(&n).Error
	return n
}
