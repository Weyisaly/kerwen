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
// Pharmacy Onboarding (Vendor Applications)
// ---------------------------------------------------------------

// PharmacyApplicationCreate submits a new pharmacy vendor application (public endpoint).
func PharmacyApplicationCreate(c *gin.Context) {
	var req vendors.VendorApplicationCreateRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Check if login already exists
	var existing users.BusinessAccount
	if err := database.DB.Where("login = ?", req.Login).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "login already exists"})
		return
	}

	// Check if application with same login exists
	var existingApp vendors.VendorApplication
	if err := database.DB.Where("login = ?", req.Login).First(&existingApp).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "application with this login already exists"})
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

	c.JSON(http.StatusCreated, gin.H{"message": "application submitted", "data": app.ToPublic()})
}

// PharmacyApplicationList returns the authenticated pharmacy's applications.
func PharmacyApplicationList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	q := database.DB.Model(&vendors.VendorApplication{}).
		Where("login = ? OR primary_phone = ?", biz.Login, biz.PrimaryPhoneNumber).
		Order("created_at DESC")

	utils.RespondPaginated[vendors.VendorApplication](c, q, "business_name", "status", "created_at")
}

// PharmacyApplicationGet returns a single application.
func PharmacyApplicationGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var app vendors.VendorApplication
	if err := database.DB.
		Preload("Documents").
		Where("business_id = ? OR (login = ? OR primary_phone = ?)", businessID, biz.Login, biz.PrimaryPhoneNumber).
		First(&app, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": app.ToPublic()})
}

// PharmacyDocumentUpload uploads a document for the pharmacy's application.
func PharmacyDocumentUpload(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	// Find the latest application for this business
	var app vendors.VendorApplication
	if err := database.DB.Where("business_id = ? OR (login = ? OR primary_phone = ?)", businessID, biz.Login, biz.PrimaryPhoneNumber).
		Order("created_at DESC").First(&app).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no application found for this business"})
		return
	}

	type docReq struct {
		Type      vendors.VendorDocumentType `json:"type" form:"type" binding:"required"`
		FileURL   string                     `json:"file_url" form:"file_url" binding:"required"`
		FileName  string                     `json:"file_name,omitempty" form:"file_name"`
		MimeType  string                     `json:"mime_type,omitempty" form:"mime_type"`
		SizeBytes int64                      `json:"size_bytes,omitempty" form:"size_bytes"`
	}
	var req docReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Upload file if multipart
	if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
		url, err := utils.UploadSingleImageFromForm(c, "file", "vendor/documents")
		if err != nil {
			utils.UploadFailure(c, err)
			return
		}
		if url != "" {
			req.FileURL = url
		}
	}

	doc := vendors.VendorDocument{
		ApplicationID:      app.ID,
		Type:               req.Type,
		FileURL:            req.FileURL,
		FileName:           req.FileName,
		MimeType:           req.MimeType,
		SizeBytes:          req.SizeBytes,
		VerificationStatus: vendors.VendorDocumentPending,
	}

	if err := database.DB.Create(&doc).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "document uploaded", "data": doc})
}

// PharmacyDocumentList returns documents for the pharmacy's application.
func PharmacyDocumentList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, businessID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business account not found"})
		return
	}

	var app vendors.VendorApplication
	if err := database.DB.Where("business_id = ? OR (login = ? OR primary_phone = ?)", businessID, biz.Login, biz.PrimaryPhoneNumber).
		Order("created_at DESC").First(&app).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no application found for this business"})
		return
	}

	var docs []vendors.VendorDocument
	database.DB.Where("application_id = ?", app.ID).Find(&docs)

	c.JSON(http.StatusOK, gin.H{"data": docs})
}
