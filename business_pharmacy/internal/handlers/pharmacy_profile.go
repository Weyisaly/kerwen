package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Profile & Settings
// ---------------------------------------------------------------

// PharmacyMe returns the authenticated pharmacy's business profile together with
// its settings and application status.
func PharmacyMe(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	q := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories")
	if err := q.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var settings vendors.VendorSettings
	if err := database.DB.Where("business_id = ?", businessID).First(&settings).Error; err != nil {
		settings = vendors.VendorSettings{BusinessID: businessID}
	}

	var app vendors.VendorApplication
	_ = database.DB.Where("login = ? OR primary_phone = ?", biz.Login, biz.PrimaryPhoneNumber).
		Order("created_at DESC").First(&app).Error

	c.JSON(http.StatusOK, gin.H{
		"business":    biz,
		"settings":    settings,
		"application": app.ToPublic(),
	})
}

// PharmacyProfileUpdate updates the authenticated pharmacy's public profile fields.
func PharmacyProfileUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	type profileUpdate struct {
		BusinessName string  `json:"business_name" form:"business_name"`
		TradeName    string  `json:"trade_name,omitempty" form:"trade_name"`
		Description  string  `json:"description,omitempty" form:"description"`
		Email        string  `json:"email" form:"email"`
		PrimaryPhone string  `json:"primary_phone_number" form:"primary_phone_number"`
		Address      string  `json:"address" form:"address"`
		CityID       *uint   `json:"city_id,omitempty" form:"city_id"`
		CountryID    *uint   `json:"country_id,omitempty" form:"country_id"`
		StateID      *uint   `json:"state_id,omitempty" form:"state_id"`
		DistrictID   *uint   `json:"district_id,omitempty" form:"district_id"`
		LocationID   *uint   `json:"location_id,omitempty" form:"location_id"`
		Longitude    float64 `json:"longitude" form:"longitude"`
		Latitude     float64 `json:"latitude" form:"latitude"`
		IsB2B        *bool   `json:"is_b2b,omitempty" form:"is_b2b"`
		IsLogistics  *bool   `json:"is_logistics,omitempty" form:"is_logistics"`
	}
	var req profileUpdate
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if strings.TrimSpace(req.Description) != "" {
		updates["description"] = strings.TrimSpace(req.Description)
	}
	if strings.TrimSpace(req.Email) != "" {
		updates["email"] = strings.TrimSpace(req.Email)
	}
	if strings.TrimSpace(req.PrimaryPhone) != "" {
		updates["primary_phone_number"] = strings.TrimSpace(req.PrimaryPhone)
	}
	if strings.TrimSpace(req.Address) != "" {
		updates["address"] = strings.TrimSpace(req.Address)
	}
	if req.CityID != nil {
		updates["city_id"] = req.CityID
	}
	if req.CountryID != nil {
		updates["country_id"] = req.CountryID
	}
	if req.StateID != nil {
		updates["state_id"] = req.StateID
	}
	if req.DistrictID != nil {
		updates["district_id"] = req.DistrictID
	}
	if req.LocationID != nil {
		updates["location_id"] = req.LocationID
	}
	updates["longitude"] = req.Longitude
	updates["latitude"] = req.Latitude
	if req.IsB2B != nil {
		updates["b2b"] = *req.IsB2B
	}
	if req.IsLogistics != nil {
		updates["is_logistics"] = *req.IsLogistics
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&biz).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Preload("BusinessCategory").Preload("BusinessType").First(&biz, businessID)
	c.JSON(http.StatusOK, gin.H{"message": "profile updated", "business": biz})
}

// PharmacyMediaUpdate uploads/updates the pharmacy logo and banner images.
func PharmacyMediaUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	updates := map[string]any{}

	if logoURL, err := utils.UploadSingleImageFromForm(c, "logo", "business/logos"); err != nil {
		utils.UploadFailure(c, err)
		return
	} else if logoURL != "" {
		updates["logo"] = logoURL
	}
	if bannerURL, err := utils.UploadSingleImageFromForm(c, "banner", "business/banners"); err != nil {
		utils.UploadFailure(c, err)
		return
	} else if bannerURL != "" {
		updates["banner"] = bannerURL
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&biz).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "media updated", "logo": biz.Logo, "banner": biz.Banner})
}

// PharmacyWorkingHoursUpdate sets the pharmacy's weekly working hours schedule.
func PharmacyWorkingHoursUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	type hoursPayload struct {
		WorkingHours string `json:"working_hours" form:"working_hours" binding:"required"` // JSON object
		IsOpen       *bool  `json:"is_open" form:"is_open"`
	}
	var req hoursPayload
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	updates := map[string]any{
		"working_hours": req.WorkingHours,
	}
	if req.IsOpen != nil {
		updates["is_open"] = *req.IsOpen
	}
	if err := database.DB.Model(&biz).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "working hours updated", "working_hours": biz.WorkingHours, "is_open": biz.IsOpen})
}

// PharmacySettingsUpdate updates the authenticated pharmacy's settings.
func PharmacySettingsUpdate(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req vendors.VendorSettingsUpdateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var settings vendors.VendorSettings
	if err := database.DB.Where("business_id = ?", businessID).First(&settings).Error; err != nil {
		settings = vendors.VendorSettings{BusinessID: businessID}
	}

	updates := map[string]any{}
	if req.ShopTitle != "" {
		updates["shop_title"] = req.ShopTitle
	}
	if req.ShopDescription != "" {
		updates["shop_description"] = req.ShopDescription
	}
	if req.ShopPolicy != "" {
		updates["shop_policy"] = req.ShopPolicy
	}
	if req.AcceptsOrders != nil {
		updates["accepts_orders"] = *req.AcceptsOrders
	}
	if req.VacationMode != nil {
		updates["vacation_mode"] = *req.VacationMode
	}
	if req.VacationMessage != "" {
		updates["vacation_message"] = req.VacationMessage
	}
	if req.AutoAcceptOrders != nil {
		updates["auto_accept_orders"] = *req.AutoAcceptOrders
	}
	if req.AllowCOD != nil {
		updates["allow_cod"] = *req.AllowCOD
	}
	if req.AllowOnlinePayment != nil {
		updates["allow_online_payment"] = *req.AllowOnlinePayment
	}
	if req.CommissionPercent != nil {
		updates["commission_percent"] = *req.CommissionPercent
	}
	if req.PayoutThreshold != nil {
		updates["payout_threshold"] = *req.PayoutThreshold
	}
	if req.PayoutPeriodDays != nil {
		updates["payout_period_days"] = *req.PayoutPeriodDays
	}
	if req.EmailNotifications != nil {
		updates["email_notifications"] = *req.EmailNotifications
	}
	if req.PushNotifications != nil {
		updates["push_notifications"] = *req.PushNotifications
	}
	if req.SMSNotifications != nil {
		updates["sms_notifications"] = *req.SMSNotifications
	}
	if req.NotifyNewOrder != nil {
		updates["notify_new_order"] = *req.NotifyNewOrder
	}
	if req.NotifyLowStock != nil {
		updates["notify_low_stock"] = *req.NotifyLowStock
	}
	if req.NotifyNewReview != nil {
		updates["notify_new_review"] = *req.NotifyNewReview
	}

	if settings.ID == 0 {
		if len(updates) > 0 {
			updates["business_id"] = businessID
		}
		if err := database.DB.Create(&vendors.VendorSettings{
			BusinessID: businessID,
		}).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		_ = database.DB.Where("business_id = ?", businessID).First(&settings)
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&settings).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	_ = database.DB.Where("business_id = ?", businessID).First(&settings)
	c.JSON(http.StatusOK, gin.H{"message": "settings updated", "settings": settings})
}

// PharmacyStatus returns the pharmacy's current operational status (open/busy/vacation).
func PharmacyStatus(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.Select("id", "name", "is_open", "is_busy", "status").First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var settings vendors.VendorSettings
	_ = database.DB.Where("business_id = ?", businessID).First(&settings)

	c.JSON(http.StatusOK, gin.H{
		"business_id":    biz.ID,
		"name":           biz.Name,
		"is_open":        biz.IsOpen,
		"is_busy":        biz.IsBusy,
		"status":         biz.Status,
		"vacation_mode":  settings.VacationMode,
		"accepts_orders": settings.AcceptsOrders,
		"updated_at":     biz.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	})
}

// PharmacyStatusToggle toggles is_open / is_busy for the pharmacy.
func PharmacyStatusToggle(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	type toggleReq struct {
		IsOpen *bool `json:"is_open,omitempty" form:"is_open"`
		IsBusy *bool `json:"is_busy,omitempty" form:"is_busy"`
	}
	var req toggleReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]any{}
	if req.IsOpen != nil {
		updates["is_open"] = *req.IsOpen
	}
	if req.IsBusy != nil {
		updates["is_busy"] = *req.IsBusy
	}
	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at least one of is_open or is_busy is required"})
		return
	}

	if err := database.DB.Model(&biz).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "status updated",
		"is_open": biz.IsOpen,
		"is_busy": biz.IsBusy,
	})
}
