package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/delivery"
	"caravan/shared/pkg/models/logistics"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Logistics Proof of Delivery Management
// ---------------------------------------------------------------

// LogisticProofList returns proofs for a delivery call.
func LogisticProofList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	q := database.DB.Model(&logistics.DeliveryProof{}).Where("delivery_call_id = ?", call.ID)

	if proofType := strings.TrimSpace(c.Query("type")); proofType != "" {
		q = q.Where("type = ?", logistics.ProofType(proofType))
	}

	if verified := strings.TrimSpace(c.Query("verified")); verified != "" {
		q = q.Where("verified = ?", verified == "true" || verified == "1")
	}

	q = q.Order("captured_at DESC")

	utils.RespondPaginated[logistics.DeliveryProof](c, q, "type", "captured_by", "verified", "captured_at")
}

// LogisticProofGet returns a single proof.
func LogisticProofGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var proof logistics.DeliveryProof
	if err := database.DB.Where("delivery_call_id = ?", call.ID).
		First(&proof, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proof not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": proof})
}

// LogisticProofUpload uploads a proof for a delivery call.
func LogisticProofUpload(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	type proofReq struct {
		Type          string  `json:"type" form:"type" binding:"required"`
		URL           string  `json:"url" form:"url"` // For photos
		Latitude      float64 `json:"latitude" form:"latitude" binding:"required"`
		Longitude     float64 `json:"longitude" form:"longitude" binding:"required"`
		Accuracy      float64 `json:"accuracy,omitempty" form:"accuracy"`
		CapturedBy    string  `json:"captured_by" form:"captured_by"` // DRIVER, CUSTOMER, SYSTEM
		OTPCode       string  `json:"otp_code,omitempty" form:"otp_code"`
		BarcodeValue  string  `json:"barcode_value,omitempty" form:"barcode_value"`
		SignatureData string  `json:"signature_data,omitempty" form:"signature_data"`
		SignerName    string  `json:"signer_name,omitempty" form:"signer_name"`
		Notes         string  `json:"notes,omitempty" form:"notes"`
	}
	var req proofReq
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Handle multipart file upload for photos
	if req.URL == "" && (req.Type == string(logistics.ProofTypePickupPhoto) ||
		req.Type == string(logistics.ProofTypeDropoffPhoto) ||
		req.Type == string(logistics.ProofTypeDamagePhoto) ||
		req.Type == string(logistics.ProofTypePackageLabel) ||
		req.Type == string(logistics.ProofTypeCustomerSelfie) ||
		req.Type == string(logistics.ProofTypeIDCard)) {
		if ct := c.GetHeader("Content-Type"); ct != "" && strings.Contains(ct, "multipart/form-data") {
			url, err := utils.UploadSingleImageFromForm(c, "file", "proofs")
			if err != nil {
				utils.UploadFailure(c, err)
				return
			}
			if url != "" {
				req.URL = url
			}
		}
		if req.URL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "photo file required for this proof type"})
			return
		}
	}

	capturedBy := logistics.ProofCapturedByDriver
	if req.CapturedBy != "" {
		capturedBy = logistics.ProofCapturedBy(req.CapturedBy)
	}

	proof := logistics.DeliveryProof{
		DeliveryCallID: call.ID,
		Type:           logistics.ProofType(req.Type),
		URL:            req.URL,
		Latitude:       req.Latitude,
		Longitude:      req.Longitude,
		Accuracy:       req.Accuracy,
		CapturedAt:     time.Now().UTC(),
		CapturedBy:     capturedBy,
		Verified:       true, // Auto-verify for now
		OTPCode:        req.OTPCode,
		BarcodeValue:   req.BarcodeValue,
		SignatureData:  req.SignatureData,
		SignerName:     req.SignerName,
		Notes:          req.Notes,
	}

	if err := database.DB.Create(&proof).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "proof uploaded", "data": proof})
}

// LogisticProofVerify marks a proof as verified/unverified.
func LogisticProofVerify(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var req struct {
		Verified bool `json:"verified" form:"verified" binding:"required"`
	}
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var proof logistics.DeliveryProof
	if err := database.DB.Where("delivery_call_id = ?", call.ID).
		First(&proof, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proof not found"})
		return
	}

	now := time.Now().UTC()
	proof.Verified = req.Verified
	if req.Verified {
		proof.VerifiedAt = &now
		// proof.VerifiedBy = &businessID // Would need admin ID
	} else {
		proof.VerifiedAt = nil
		proof.VerifiedBy = nil
	}

	if err := database.DB.Save(&proof).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "proof verification updated", "data": proof})
}

// LogisticProofDelete deletes a proof (admin only).
func LogisticProofDelete(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	// Verify delivery call belongs to this business
	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var proof logistics.DeliveryProof
	if err := database.DB.Where("delivery_call_id = ?", call.ID).
		First(&proof, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "proof not found"})
		return
	}

	// Soft delete
	if err := database.DB.Delete(&proof).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "proof deleted"})
}

// LogisticProofStats returns proof statistics for a delivery.
func LogisticProofStats(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var call delivery.DeliveryCall
	if err := database.DB.Where("business_id = ?", businessID).
		First(&call, c.Param("delivery_id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery not found"})
		return
	}

	var proofs []logistics.DeliveryProof
	database.DB.Where("delivery_call_id = ?", call.ID).Find(&proofs)

	stats := gin.H{
		"total_proofs":      len(proofs),
		"verified_proofs":   0,
		"unverified_proofs": 0,
		"by_type":           make(map[string]int),
		"by_captured_by":    make(map[string]int),
	}

	for _, p := range proofs {
		if p.Verified {
			stats["verified_proofs"] = stats["verified_proofs"].(int) + 1
		} else {
			stats["unverified_proofs"] = stats["unverified_proofs"].(int) + 1
		}
		stats["by_type"].(map[string]int)[string(p.Type)]++
		stats["by_captured_by"].(map[string]int)[string(p.CapturedBy)]++
	}

	c.JSON(http.StatusOK, gin.H{"data": stats})
}
