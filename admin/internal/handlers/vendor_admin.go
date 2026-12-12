package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func vendorAdminQuery[T any](c *gin.Context, model any, sortFields ...string) {
	q := database.DB.Model(model)
	if raw := strings.TrimSpace(c.Query("business_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "business_id must be a positive integer"})
			return
		}
		switch model.(type) {
		case *location.CurrencyRateHistory:
			c.JSON(http.StatusBadRequest, gin.H{"error": "business_id is not a valid filter for currency-rate history"})
			return
		case *vendors.VendorDocument:
			c.JSON(http.StatusBadRequest, gin.H{"error": "use application_id to filter vendor documents"})
			return
		default:
			q = q.Where("business_id = ?", id)
		}
	}
	if raw := strings.TrimSpace(c.Query("application_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "application_id must be a positive integer"})
			return
		}
		if _, ok := model.(*vendors.VendorDocument); !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "application_id is only valid for vendor documents"})
			return
		}
		q = q.Where("application_id = ?", id)
	}
	if raw := strings.TrimSpace(c.Query("currency_rate_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "currency_rate_id must be a positive integer"})
			return
		}
		if _, ok := model.(*location.CurrencyRateHistory); !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "currency_rate_id is only valid for currency-rate history"})
			return
		}
		q = q.Where("currency_rate_id = ?", id)
	}
	statusSupported := true
	switch model.(type) {
	case *vendors.VendorSettings, *vendors.VendorStaffRole, *location.CurrencyRateHistory:
		statusSupported = false
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		if !statusSupported {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status is not a valid filter for this resource"})
			return
		}
		q = q.Where("status = ?", status)
	}
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		switch model.(type) {
		case *vendors.VendorApplication:
			q = applySearchILIKE(q, search, "business_name", "login", "email", "primary_phone")
		case *vendors.VendorCoupon:
			q = applySearchILIKE(q, search, "name", "coupon_code", "code")
		case *vendors.VendorEarning, *vendors.VendorPayout, *vendors.ReturnRequest:
			q = applySearchILIKE(q, search, "code")
		case *vendors.VendorDocument:
			q = applySearchILIKE(q, search, "code", "file_name", "label")
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "search is not supported for this resource"})
			return
		}
	}
	utils.RespondPaginated[T](c, q, sortFields...)
}
func ListVendorApplications(c *gin.Context) {
	vendorAdminQuery[vendors.VendorApplication](c, &vendors.VendorApplication{}, "created_at", "business_name", "status")
}
func GetVendorApplication(c *gin.Context) {
	getModelByID[vendors.VendorApplication](c, "BusinessCategory", "BusinessType", "Documents", "BusinessAccount")
}
func ListVendorDocuments(c *gin.Context) {
	vendorAdminQuery[vendors.VendorDocument](c, &vendors.VendorDocument{}, "created_at", "status", "document_type")
}
func GetVendorDocument(c *gin.Context) { getModelByID[vendors.VendorDocument](c) }
func ListVendorEarnings(c *gin.Context) {
	vendorAdminQuery[vendors.VendorEarning](c, &vendors.VendorEarning{}, "occurred_at", "net_amount", "status")
}
func GetVendorEarning(c *gin.Context) { getModelByID[vendors.VendorEarning](c) }
func ListVendorPayouts(c *gin.Context) {
	vendorAdminQuery[vendors.VendorPayout](c, &vendors.VendorPayout{}, "requested_at", "requested_amount", "status")
}
func GetVendorPayout(c *gin.Context) { getModelByID[vendors.VendorPayout](c, "Earnings") }
func ListVendorCoupons(c *gin.Context) {
	vendorAdminQuery[vendors.VendorCoupon](c, &vendors.VendorCoupon{}, "created_at", "name", "status", "expires_at")
}
func GetVendorCoupon(c *gin.Context) { getModelByID[vendors.VendorCoupon](c) }
func ListVendorSettings(c *gin.Context) {
	vendorAdminQuery[vendors.VendorSettings](c, &vendors.VendorSettings{}, "business_id", "updated_at")
}
func GetVendorSettings(c *gin.Context) {
	var settings vendors.VendorSettings
	if err := database.DB.Where("business_id = ?", c.Param("id")).First(&settings).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor settings not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": settings})
}
func ListVendorStaffRoles(c *gin.Context) {
	vendorAdminQuery[vendors.VendorStaffRole](c, &vendors.VendorStaffRole{}, "business_id", "name", "created_at")
}
func GetVendorStaffRole(c *gin.Context) { getModelByID[vendors.VendorStaffRole](c) }
func ListVendorReturns(c *gin.Context) {
	vendorAdminQuery[vendors.ReturnRequest](c, &vendors.ReturnRequest{}, "created_at", "status", "refund_amount")
}
func GetVendorReturn(c *gin.Context) { getModelByID[vendors.ReturnRequest](c) }
func ListCurrencyRateHistory(c *gin.Context) {
	vendorAdminQuery[location.CurrencyRateHistory](c, &location.CurrencyRateHistory{}, "effective_at", "from_currency", "to_currency")
}
func GetCurrencyRateHistory(c *gin.Context) { getModelByID[location.CurrencyRateHistory](c) }

var errVendorApplicationAlreadyReviewed = errors.New("vendor application has already been reviewed")

func ReviewVendorApplication(c *gin.Context) {
	var req vendors.VendorApplicationReviewRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.VendorApplicationApproved && req.Status != vendors.VendorApplicationRejected {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	adminID := middleware.GetUserID(c)
	now := time.Now().UTC()
	var app vendors.VendorApplication
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&app, id).Error; err != nil {
			return err
		}
		if app.Status == vendors.VendorApplicationApproved || app.Status == vendors.VendorApplicationRejected {
			return errVendorApplicationAlreadyReviewed
		}
		app.Status = req.Status
		app.ReviewedBy = &adminID
		app.ReviewedAt = &now
		app.AdminNote = req.AdminNote
		app.RejectionReason = req.RejectionReason
		if req.Status == vendors.VendorApplicationApproved {
			var biz users.BusinessAccount
			q := tx.Where("login = ? OR primary_phone_number = ?", app.Login, app.PrimaryPhone)
			if strings.TrimSpace(app.Email) != "" {
				q = tx.Where("login = ? OR primary_phone_number = ? OR email = ?", app.Login, app.PrimaryPhone, app.Email)
			}
			err := q.First(&biz).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				biz = users.BusinessAccount{Login: app.Login, UserRole: middleware.RoleBusiness, Name: app.BusinessName, Description: app.Description, PrimaryPhoneNumber: app.PrimaryPhone, Email: app.Email, Address: app.Address, CityID: app.CityID, CountryID: app.CountryID, BusinessCategoryID: app.BusinessCategoryID, BusinessTypeID: app.BusinessTypeID, B2B: app.IsB2B, IsLogistics: app.IsLogistics, Status: users.BusinessStatusActive, IsVerified: true}
				if err := tx.Create(&biz).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else {
				if err := tx.Model(&biz).Updates(map[string]any{"status": users.BusinessStatusActive, "is_verified": true}).Error; err != nil {
					return err
				}
			}
			app.BusinessID = &biz.ID
			app.ApprovedAt = &now
			var count int64
			if err := tx.Model(&vendors.VendorSettings{}).Where("business_id = ?", biz.ID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				settings := vendors.VendorSettings{BusinessID: biz.ID, AcceptsOrders: true, AllowCod: true, AllowOnlinePayment: true, EmailNotifications: true, PushNotifications: true, NotifyNewOrder: true, NotifyLowStock: true, NotifyNewReview: true, PayoutPeriodDays: 7}
				if err := tx.Create(&settings).Error; err != nil {
					return err
				}
			}
		}
		return tx.Save(&app).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor application not found"})
		return
	}
	if errors.Is(err, errVendorApplicationAlreadyReviewed) {
		c.JSON(http.StatusConflict, gin.H{"error": "application has already been reviewed"})
		return
	}
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	_ = database.DB.Preload("BusinessCategory").Preload("BusinessType").Preload("Documents").Preload("BusinessAccount").First(&app, app.ID).Error
	c.JSON(http.StatusOK, gin.H{"message": "application reviewed", "data": app})
}

func VerifyVendorDocument(c *gin.Context) {
	var req vendors.VendorDocumentVerifyRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.VendorDocumentApproved && req.Status != vendors.VendorDocumentRejected {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}
	var doc vendors.VendorDocument
	if err := database.DB.First(&doc, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor document not found"})
		return
	}
	now := time.Now().UTC()
	if err := database.DB.Model(&doc).Updates(map[string]any{"status": req.Status, "verified_by": middleware.GetUserID(c), "verified_at": &now, "verification_note": req.Note}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	_ = database.DB.First(&doc, doc.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": doc})
}

func ProcessVendorPayout(c *gin.Context) {
	var req vendors.VendorPayoutProcessRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var payout vendors.VendorPayout
	if err := database.DB.First(&payout, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor payout not found"})
		return
	}
	allowed := map[vendors.VendorPayoutStatus]bool{vendors.VendorPayoutApproved: true, vendors.VendorPayoutProcessing: true, vendors.VendorPayoutCompleted: true, vendors.VendorPayoutFailed: true, vendors.VendorPayoutCancelled: true}
	if !allowed[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payout status"})
		return
	}
	transitions := map[vendors.VendorPayoutStatus]map[vendors.VendorPayoutStatus]bool{
		vendors.VendorPayoutPending:    {vendors.VendorPayoutApproved: true, vendors.VendorPayoutFailed: true, vendors.VendorPayoutCancelled: true},
		vendors.VendorPayoutApproved:   {vendors.VendorPayoutProcessing: true, vendors.VendorPayoutFailed: true, vendors.VendorPayoutCancelled: true},
		vendors.VendorPayoutProcessing: {vendors.VendorPayoutCompleted: true, vendors.VendorPayoutFailed: true},
	}
	if !transitions[payout.Status][req.Status] {
		c.JSON(http.StatusConflict, gin.H{"error": "invalid payout status transition"})
		return
	}
	now := time.Now().UTC()
	updates := map[string]any{"status": req.Status, "approved_by": middleware.GetUserID(c), "admin_note": req.AdminNote, "reference": req.Reference, "failure_reason": req.FailureReason}
	switch req.Status {
	case vendors.VendorPayoutApproved:
		updates["approved_at"] = &now
	case vendors.VendorPayoutProcessing:
		updates["processed_at"] = &now
	case vendors.VendorPayoutCompleted:
		updates["completed_at"] = &now
	}
	result := database.DB.Model(&vendors.VendorPayout{}).Where("id = ? AND status = ?", payout.ID, payout.Status).Updates(updates)
	if result.Error != nil {
		utils.InternalError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "payout status changed; reload and retry"})
		return
	}
	_ = database.DB.First(&payout, payout.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": payout})
}

func SetVendorCouponStatus(c *gin.Context) {
	var req struct {
		Status vendors.VendorCouponStatus `json:"status" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.VendorCouponActive && req.Status != vendors.VendorCouponInactive {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be ACTIVE or INACTIVE"})
		return
	}
	var coupon vendors.VendorCoupon
	if err := database.DB.First(&coupon, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor coupon not found"})
		return
	}
	if err := database.DB.Model(&coupon).Update("status", req.Status).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	coupon.Status = req.Status
	c.JSON(http.StatusOK, gin.H{"data": coupon})
}

func UpdateVendorSettings(c *gin.Context) {
	var settings vendors.VendorSettings
	if err := database.DB.Where("business_id = ?", c.Param("id")).First(&settings).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor settings not found"})
		return
	}
	var req struct {
		ShopTitle          *string  `json:"shop_title"`
		ShopDescription    *string  `json:"shop_description"`
		ShopPolicy         *string  `json:"shop_policy"`
		AcceptsOrders      *bool    `json:"accepts_orders"`
		VacationMode       *bool    `json:"vacation_mode"`
		VacationMessage    *string  `json:"vacation_message"`
		AutoAcceptOrders   *bool    `json:"auto_accept_orders"`
		AllowCod           *bool    `json:"allow_cod"`
		AllowOnlinePayment *bool    `json:"allow_online_payment"`
		CommissionPercent  *float64 `json:"commission_percent"`
		PayoutThreshold    *float64 `json:"payout_threshold"`
		PayoutPeriodDays   *int     `json:"payout_period_days"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updates := map[string]any{}
	if req.ShopTitle != nil {
		updates["shop_title"] = *req.ShopTitle
	}
	if req.ShopDescription != nil {
		updates["shop_description"] = *req.ShopDescription
	}
	if req.ShopPolicy != nil {
		updates["shop_policy"] = *req.ShopPolicy
	}
	if req.AcceptsOrders != nil {
		updates["accepts_orders"] = *req.AcceptsOrders
	}
	if req.VacationMode != nil {
		updates["vacation_mode"] = *req.VacationMode
	}
	if req.VacationMessage != nil {
		updates["vacation_message"] = *req.VacationMessage
	}
	if req.AutoAcceptOrders != nil {
		updates["auto_accept_orders"] = *req.AutoAcceptOrders
	}
	if req.AllowCod != nil {
		updates["allow_cod"] = *req.AllowCod
	}
	if req.AllowOnlinePayment != nil {
		updates["allow_online_payment"] = *req.AllowOnlinePayment
	}
	if req.CommissionPercent != nil {
		if *req.CommissionPercent < 0 || *req.CommissionPercent > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "commission_percent must be between 0 and 100"})
			return
		}
		updates["commission_percent"] = *req.CommissionPercent
	}
	if req.PayoutThreshold != nil {
		if *req.PayoutThreshold < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "payout_threshold must be non-negative"})
			return
		}
		updates["payout_threshold"] = *req.PayoutThreshold
	}
	if req.PayoutPeriodDays != nil {
		if *req.PayoutPeriodDays < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "payout_period_days must be non-negative"})
			return
		}
		updates["payout_period_days"] = *req.PayoutPeriodDays
	}
	if len(updates) > 0 {
		if err := database.DB.Model(&settings).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}
	_ = database.DB.First(&settings, settings.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": settings})
}

func ResolveVendorReturn(c *gin.Context) {
	var req struct {
		Status       vendors.ReturnStatus `json:"status" binding:"required"`
		RefundAmount *float64             `json:"refund_amount,omitempty"`
		Note         string               `json:"note,omitempty"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.ReturnStatusApproved && req.Status != vendors.ReturnStatusRejected {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}
	var ret vendors.ReturnRequest
	if err := database.DB.First(&ret, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "return request not found"})
		return
	}
	if ret.Status != vendors.ReturnStatusPending {
		c.JSON(http.StatusConflict, gin.H{"error": "return request is already resolved"})
		return
	}
	if req.RefundAmount != nil && *req.RefundAmount < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refund_amount must be non-negative"})
		return
	}
	now := time.Now().UTC()
	updates := map[string]any{"status": req.Status, "resolved_at": &now, "merchant_reply": strings.TrimSpace(req.Note)}
	if req.RefundAmount != nil {
		updates["refund_amount"] = *req.RefundAmount
	}
	result := database.DB.Model(&vendors.ReturnRequest{}).Where("id = ? AND status = ?", ret.ID, vendors.ReturnStatusPending).Updates(updates)
	if result.Error != nil {
		utils.InternalError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "return request status changed"})
		return
	}
	_ = database.DB.First(&ret, ret.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": ret})
}

func CreateVendorStaffRole(c *gin.Context) {
	var req struct {
		BusinessID  uint     `json:"business_id" binding:"required"`
		Name        string   `json:"name" binding:"required"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
		IsDefault   bool     `json:"is_default"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	role := vendors.VendorStaffRole{BusinessID: req.BusinessID, Name: strings.TrimSpace(req.Name), Description: strings.TrimSpace(req.Description), Permissions: datatypes.NewJSONType(req.Permissions), IsDefault: req.IsDefault, IsActive: true}
	if err := database.DB.Create(&role).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": role})
}
func UpdateVendorStaffRole(c *gin.Context) {
	var role vendors.VendorStaffRole
	if err := database.DB.First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor staff role not found"})
		return
	}
	if role.IsSystem {
		c.JSON(http.StatusForbidden, gin.H{"error": "system role cannot be edited"})
		return
	}
	var req struct {
		Name        *string   `json:"name"`
		Description *string   `json:"description"`
		Permissions *[]string `json:"permissions"`
		IsActive    *bool     `json:"is_active"`
		IsDefault   *bool     `json:"is_default"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name cannot be empty"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.Permissions != nil {
		updates["permissions"] = datatypes.NewJSONType(*req.Permissions)
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.IsDefault != nil {
		updates["is_default"] = *req.IsDefault
	}
	if len(updates) > 0 {
		if err := database.DB.Model(&role).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}
	_ = database.DB.First(&role, role.ID).Error
	c.JSON(http.StatusOK, gin.H{"data": role})
}
func DeleteVendorStaffRole(c *gin.Context) {
	var role vendors.VendorStaffRole
	if err := database.DB.First(&role, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vendor staff role not found"})
		return
	}
	if role.IsSystem {
		c.JSON(http.StatusForbidden, gin.H{"error": "system role cannot be deleted"})
		return
	}
	if err := database.DB.Delete(&role).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "vendor staff role deleted"})
}

func UpdateVendorCouponStatus(c *gin.Context) { SetVendorCouponStatus(c) }
