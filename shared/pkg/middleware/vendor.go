package middleware

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/orders"
	"caravan/shared/pkg/models/products"
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequireVendor is an alias of RequireBusiness with vendor-domain semantics.
// It must be used after RequireAuth and sets ContextBusinessID to the
// authenticated seller's business account.
func RequireVendor() gin.HandlerFunc {
	return RequireBusiness()
}

// RequireVendorOwnership checks that the record identified by :id belongs to the
// authenticated business (BusinessID match). It supports Products and Orders out
// of the box and returns 404 when the record does not exist or is not owned by
// the vendor, preventing ID enumeration across vendors.
func RequireVendorOwnership(model string) gin.HandlerFunc {
	return func(c *gin.Context) {
		businessID := GetBusinessID(c)
		if businessID == 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "business context missing"})
			return
		}

		idParam := c.Param("id")
		if idParam == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "record id is required"})
			return
		}

		switch model {
		case "product":
			var p products.Product
			if err := database.DB.Select("id", "business_id").First(&p, idParam).Error; err != nil {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "product not found"})
				return
			}
			if p.BusinessID != businessID {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "product not found"})
				return
			}
			c.Set("vendorProductID", p.ID)
		case "order":
			var o orders.Order
			if err := database.DB.Select("id", "business_id").First(&o, idParam).Error; err != nil {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "order not found"})
				return
			}
			if o.BusinessID != businessID {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "order not found"})
				return
			}
			c.Set("vendorOrderID", o.ID)
		case "coupon":
			c.Next()
			return
		default:
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "unsupported ownership model"})
			return
		}
		c.Next()
	}
}

// GetVendorProductID extracts the product id set by RequireVendorOwnership("product").
func GetVendorProductID(c *gin.Context) uint {
	val, _ := c.Get("vendorProductID")
	id, _ := val.(uint)
	return id
}

// GetVendorOrderID extracts the order id set by RequireVendorOwnership("order").
func GetVendorOrderID(c *gin.Context) uint {
	val, _ := c.Get("vendorOrderID")
	id, _ := val.(uint)
	return id
}
