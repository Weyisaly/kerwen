package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Cafe Returns / Refunds Management
// ---------------------------------------------------------------

// CafeReturnList returns the cafe's return requests.
func CafeReturnList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&vendors.VendorReturn{}).Where("business_id = ?", businessID)

	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.VendorReturnStatus(status))
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("customer_name ILIKE ? OR code ILIKE ?", like, like)
	}

	q = q.Preload("Items").Order("created_at DESC")

	utils.RespondPaginated[vendors.VendorReturn](c, q, "code", "customer_name", "status", "created_at")
}

// CafeReturnGet returns a single return request.
func CafeReturnGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var ret vendors.VendorReturn
	if err := database.DB.
		Preload("Items").
		Where("business_id = ?", businessID).
		First(&ret, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "return not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": ret})
}

// CafeReturnRespond responds to a return request (approve/reject).
func CafeReturnRespond(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorReturnRespondRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var ret vendors.VendorReturn
	if err := database.DB.Where("business_id = ?", businessID).
		First(&ret, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "return not found"})
		return
	}

	ret.Status = req.Status
	if req.ResolutionNote != "" {
		ret.ResolutionNote = req.ResolutionNote
	}
	now := time.Now().UTC()
	ret.ResolvedAt = &now

	if err := database.DB.Save(&ret).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// If approved, could trigger refund process here

	c.JSON(http.StatusOK, gin.H{"message": "return responded", "data": ret})
}
