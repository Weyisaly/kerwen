package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/models/vendors"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------
// Vendor Onboarding (Public -> VendorApplication)
// ---------------------------------------------------------------

// VendorApply submits a new seller/vendor onboarding application.
// Authenticated customers or guests may apply; an account is created/activated
// only after admin approval.
func VendorApply(c *gin.Context) {
	var req vendors.VendorApplicationCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Login = strings.TrimSpace(req.Login)
	req.Email = strings.TrimSpace(req.Email)
	req.PrimaryPhone = strings.TrimSpace(req.PrimaryPhone)
	if req.Login == "" || req.PrimaryPhone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login and primary_phone are required"})
		return
	}

	// Duplicate application check by login / phone
	var existing vendors.VendorApplication
	if err := database.DB.
		Where("login = ? OR primary_phone = ?", req.Login, req.PrimaryPhone).
		Where("status IN ?", []vendors.VendorApplicationStatus{
			vendors.VendorApplicationPending,
			vendors.VendorApplicationUnderReview,
		}).
		First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "an application with this login or phone is already pending"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.InternalError(c, err)
		return
	}

	app := vendors.VendorApplication{
		BusinessName:       req.BusinessName,
		TradeName:          req.TradeName,
		Login:              req.Login,
		Email:              req.Email,
		PrimaryPhone:       req.PrimaryPhone,
		BusinessCategoryID: req.BusinessCategoryID,
		BusinessTypeID:     req.BusinessTypeID,
		TaxID:              req.TaxID,
		RegistrationNumber: req.RegistrationNumber,
		Description:        req.Description,
		Address:            req.Address,
		CityID:             req.CityID,
		CountryID:          req.CountryID,
		IsB2B:              req.IsB2B,
		IsLogistics:        req.IsLogistics,
		AcceptsReturns:     req.AcceptsReturns,
		Status:             vendors.VendorApplicationPending,
	}

	if err := database.DB.Create(&app).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Preload category/type for a nicer response
	_ = database.DB.Preload("BusinessCategory").Preload("BusinessType").First(&app, app.ID)

	c.JSON(http.StatusCreated, gin.H{
		"message": "vendor application submitted successfully",
		"data":    app.ToPublic(),
	})
}

// VendorApplicationList returns the authenticated vendor's own application(s).
// Admin can list all applications when using RequireAdmin.
func VendorApplicationList(c *gin.Context) {
	q := database.DB.Model(&vendors.VendorApplication{}).
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Documents")

	// Non-admin users see only their own applications (matched by login/email/phone
	// from the authenticated business account).
	if middleware.GetUserRole(c) != middleware.RoleAdmin {
		var biz users.BusinessAccount
		if err := database.DB.Select("login", "email", "primary_phone_number").First(&biz, middleware.GetUserID(c)).Error; err == nil {
			q = q.Where("login = ? OR email = ? OR primary_phone = ?", biz.Login, biz.Email, biz.PrimaryPhoneNumber)
		}
	}

	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("business_name ILIKE ? OR login ILIKE ? OR email ILIKE ?", like, like, like)
	}
	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		q = q.Where("status = ?", vendors.VendorApplicationStatus(status))
	}

	utils.RespondPaginated[vendors.VendorApplication](c, q, "created_at", "business_name", "status")
}

// VendorApplicationGet returns a single application by id. Owners see their own;
// admins see any.
func VendorApplicationGet(c *gin.Context) {
	var app vendors.VendorApplication
	q := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Documents")

	if middleware.GetUserRole(c) != middleware.RoleAdmin {
		var biz users.BusinessAccount
		if err := database.DB.Select("login", "email", "primary_phone_number").First(&biz, middleware.GetUserID(c)).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
			return
		}
		q = q.Where("login = ? OR email = ? OR primary_phone = ?", biz.Login, biz.Email, biz.PrimaryPhoneNumber)
	}

	if err := q.First(&app, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": app.ToPublic()})
}

// VendorApplicationReview approves or rejects a vendor application (admin only).
// On approval it activates/creates the linked BusinessAccount.
func VendorApplicationReview(c *gin.Context) {
	var req vendors.VendorApplicationReviewRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != vendors.VendorApplicationApproved && req.Status != vendors.VendorApplicationRejected {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be APPROVED or REJECTED"})
		return
	}

	var app vendors.VendorApplication
	if err := database.DB.First(&app, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
		return
	}
	if app.Status == vendors.VendorApplicationApproved || app.Status == vendors.VendorApplicationRejected {
		c.JSON(http.StatusConflict, gin.H{"error": "application already reviewed"})
		return
	}

	now := time.Now().UTC()
	updates := map[string]any{
		"status":           req.Status,
		"reviewed_by":      middleware.GetUserID(c),
		"reviewed_at":      &now,
		"admin_note":       req.AdminNote,
		"rejection_reason": req.RejectionReason,
	}

	if req.Status == vendors.VendorApplicationApproved {
		updates["approved_at"] = &now

		// Activate or create the linked BusinessAccount.
		var biz users.BusinessAccount
		if err := database.DB.Where("login = ? OR email = ? OR primary_phone_number = ?",
			app.Login, app.Email, app.PrimaryPhone).First(&biz).Error; err != nil {
			// Create a new business account from the application.
			biz = users.BusinessAccount{
				Login:              app.Login,
				Password:           "", // no password set; vendor must set via reset flow
				UserRole:           middleware.RoleBusiness,
				Name:               app.BusinessName,
				Description:        app.Description,
				PrimaryPhoneNumber: app.PrimaryPhone,
				Email:              app.Email,
				Address:            app.Address,
				CityID:             app.CityID,
				CountryID:          app.CountryID,
				BusinessCategoryID: app.BusinessCategoryID,
				BusinessTypeID:     app.BusinessTypeID,
				B2B:                app.IsB2B,
				IsLogistics:        app.IsLogistics,
				Status:             users.BusinessStatusActive,
				IsVerified:         true,
			}
			if err := database.DB.Create(&biz).Error; err != nil {
				utils.InternalError(c, err)
				return
			}
			// Ensure default settings exist for the new vendor.
			_ = ensureVendorSettings(biz.ID)
		} else {
			// Activate existing account.
			database.DB.Model(&biz).Updates(map[string]any{
				"status":      users.BusinessStatusActive,
				"is_verified": true,
			})
			_ = ensureVendorSettings(biz.ID)
		}
		updates["business_id"] = &biz.ID
	}

	if err := database.DB.Model(&app).Updates(updates).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	_ = database.DB.Preload("BusinessCategory").Preload("BusinessType").Preload("Documents").First(&app, app.ID)

	c.JSON(http.StatusOK, gin.H{
		"message": "application reviewed",
		"data":    app.ToPublic(),
	})
}

// ensureVendorSettings creates default settings for a business if none exist.
func ensureVendorSettings(businessID uint) error {
	var count int64
	if err := database.DB.Model(&vendors.VendorSettings{}).Where("business_id = ?", businessID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	settings := vendors.VendorSettings{
		BusinessID:         businessID,
		AcceptsOrders:      true,
		AutoAcceptOrders:   false,
		AllowCod:           true,
		AllowOnlinePayment: true,
		CommissionPercent:  0,
		PayoutThreshold:    0,
		PayoutPeriodDays:   7,
		EmailNotifications: true,
		PushNotifications:  true,
		SMSNotifications:   false,
		NotifyNewOrder:     true,
		NotifyLowStock:     true,
		NotifyNewReview:    true,
	}
	return database.DB.Create(&settings).Error
}

// ---------------------------------------------------------------
// Vendor Documents (KYC)
// ---------------------------------------------------------------

// VendorDocumentUpload attaches a KYC document to the authenticated vendor's
// latest pending application.
func VendorDocumentUpload(c *gin.Context) {
	// Find the latest application for this vendor (by login/phone match).
	var biz users.BusinessAccount
	if err := database.DB.First(&biz, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var app vendors.VendorApplication
	if err := database.DB.Where("login = ? OR primary_phone = ?", biz.Login, biz.PrimaryPhoneNumber).
		Order("created_at DESC").First(&app).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no vendor application found"})
		return
	}
	if app.Status == vendors.VendorApplicationApproved || app.Status == vendors.VendorApplicationRejected {
		c.JSON(http.StatusConflict, gin.H{"error": "documents cannot be added to a reviewed application"})
		return
	}

	documentType := vendors.VendorDocumentType(strings.TrimSpace(c.PostForm("document_type")))
	label := strings.TrimSpace(c.PostForm("label"))
	if documentType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "document_type is required"})
		return
	}

	url, err := utils.UploadSingleImageFromForm(c, "file", "kyc")
	if err != nil {
		utils.UploadFailure(c, err)
		return
	}

	doc := vendors.VendorDocument{
		ApplicationID: app.ID,
		DocumentType:  documentType,
		Label:         label,
		FileURL:       url,
		Status:        vendors.VendorDocumentUnverified,
	}
	// Best effort file name / size extraction from the stored URL is skipped;
	// clients can supply label. File size/mime are left at defaults.
	if err := database.DB.Create(&doc).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "document uploaded", "data": doc})
}

// VendorDocumentList lists documents attached to an application. Owners see their
// own; admins see any.
func VendorDocumentList(c *gin.Context) {
	appID := c.Param("application_id")
	if appID == "" {
		appID = c.Param("id")
	}

	q := database.DB.Model(&vendors.VendorDocument{}).Where("application_id = ?", appID)

	// Non-admin: verify ownership of the parent application.
	if middleware.GetUserRole(c) != middleware.RoleAdmin {
		var app vendors.VendorApplication
		if err := database.DB.First(&app, appID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
			return
		}
		var biz users.BusinessAccount
		if err := database.DB.First(&biz, middleware.GetUserID(c)).Error; err != nil ||
			(app.Login != biz.Login && app.PrimaryPhone != biz.PrimaryPhoneNumber) {
			c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
			return
		}
	}

	var docs []vendors.VendorDocument
	if err := q.Order("created_at DESC").Find(&docs).Error; err != nil {
		utils.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": docs})
}

// VendorDocumentVerify approves or rejects a vendor document (admin only).
func VendorDocumentVerify(c *gin.Context) {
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
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}

	now := time.Now().UTC()
	if err := database.DB.Model(&doc).Updates(map[string]any{
		"status":            req.Status,
		"verified_by":       middleware.GetUserID(c),
		"verified_at":       &now,
		"verification_note": req.Note,
	}).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "document verification updated", "data": doc})
}
