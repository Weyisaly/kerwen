package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Branch Management (Multi-location pharmacies)
// ---------------------------------------------------------------

// PharmacyBranchList returns the authenticated pharmacy's branches.
func PharmacyBranchList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&users.BusinessBranch{}).Where("business_id = ?", businessID)

	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		q = q.Where("is_active = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_main_branch")); raw != "" {
		q = q.Where("is_main_branch = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("has_dine_in")); raw != "" {
		q = q.Where("has_dine_in = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("has_delivery")); raw != "" {
		q = q.Where("has_delivery = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("has_pickup")); raw != "" {
		q = q.Where("has_pickup = ?", raw == "true" || raw == "1")
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR address ILIKE ? OR phone ILIKE ?", like, like, like)
	}

	utils.RespondPaginated[users.BusinessBranch](c, q, "name", "is_main_branch", "created_at")
}

// PharmacyBranchCreate creates a new branch for the pharmacy's business.
func PharmacyBranchCreate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var b users.BusinessBranch
	if err := utils.BindAny(c, &b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	b.BusinessID = businessID

	// If this is marked as main branch, unset any existing main branch
	if b.IsMainBranch {
		database.DB.Model(&users.BusinessBranch{}).
			Where("business_id = ? AND is_main_branch = ?", businessID, true).
			Update("is_main_branch", false)
	}

	if err := database.DB.Create(&b).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "branch created", "data": b})
}

// PharmacyBranchGet returns a single branch owned by the pharmacy's business.
func PharmacyBranchGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var b users.BusinessBranch
	if err := database.DB.Where("business_id = ?", businessID).
		First(&b, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": b})
}

// PharmacyBranchUpdate updates a branch owned by the pharmacy's business.
func PharmacyBranchUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var b users.BusinessBranch
	if err := database.DB.Where("business_id = ?", businessID).
		First(&b, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}

	if err := utils.BindAny(c, &b); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	b.BusinessID = businessID // enforce ownership

	// If this is marked as main branch, unset any existing main branch
	if b.IsMainBranch {
		database.DB.Model(&users.BusinessBranch{}).
			Where("business_id = ? AND id != ? AND is_main_branch = ?", businessID, b.ID, true).
			Update("is_main_branch", false)
	}

	if err := database.DB.Save(&b).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "branch updated", "data": b})
}

// PharmacyBranchDelete removes a branch owned by the pharmacy's business.
func PharmacyBranchDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var b users.BusinessBranch
	if err := database.DB.Where("business_id = ?", businessID).
		First(&b, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}

	// Prevent deleting the main branch
	if b.IsMainBranch {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete the main branch; assign another branch as main first"})
		return
	}

	if err := database.DB.Delete(&b).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "branch deleted"})
}

// PharmacyBranchToggle toggles is_active / is_open for a branch.
func PharmacyBranchToggle(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var b users.BusinessBranch
	if err := database.DB.Where("business_id = ?", businessID).
		First(&b, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}

	type toggleReq struct {
		IsActive *bool `json:"is_active,omitempty" form:"is_active"`
		IsOpen   *bool `json:"is_open,omitempty" form:"is_open"`
	}
	var req toggleReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.IsOpen != nil {
		updates["is_open"] = *req.IsOpen
	}
	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one of is_active or is_open is required"})
		return
	}

	if err := database.DB.Model(&b).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "branch status updated", "is_active": b.IsActive, "is_open": b.IsOpen})
}

// PharmacyBranchEmployees returns employees assigned to a specific branch.
func PharmacyBranchEmployees(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify branch ownership
	var b users.BusinessBranch
	if err := database.DB.Where("business_id = ?", businessID).
		First(&b, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "branch not found"})
		return
	}

	q := database.DB.Model(&users.BusinessEmployee{}).
		Where("business_id = ? AND branch_id = ?", businessID, b.ID)
	utils.RespondPaginated[users.BusinessEmployee](c, q, "first_name", "role", "created_at")
}
