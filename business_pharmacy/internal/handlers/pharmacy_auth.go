package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	pharmacyResetOTPPurpose    = "PASSWORD_RESET"
	pharmacyResetOTPEntityType = "BUSINESS_PHARMACY"
	pharmacyResetOTPTTL        = 10 * time.Minute
)

type businessPharmacyLoginRequest struct {
	Email    string `json:"email" form:"email"`
	Login    string `json:"login" form:"login"`
	Password string `json:"password" form:"password" binding:"required"`
}

// BusinessPharmacyLogin authenticates a pharmacy business account by login or email.
func BusinessPharmacyLogin(c *gin.Context) {
	var req businessPharmacyLoginRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email/login and password are required"})
		return
	}

	identifier := strings.TrimSpace(req.Email)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Login)
	}
	if identifier == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email/login and password are required"})
		return
	}

	var biz users.BusinessAccount
	err := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		Where("LOWER(TRIM(email)) = LOWER(?) OR LOWER(TRIM(login)) = LOWER(?)", identifier, identifier).
		First(&biz).Error
	if err != nil {
		auth.CheckPasswordOrDummy(req.Password, "", false)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !auth.CheckPasswordOrDummy(req.Password, biz.Password, true) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if !auth.IsPharmacyBusiness(&biz) {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied: invalid business account type"})
		return
	}

	if !biz.IsActiveStatus() {
		c.JSON(http.StatusForbidden, gin.H{"error": "business pharmacy account is not active"})
		return
	}

	access, refresh, err := auth.GenerateTokens(biz.ID, middleware.RoleBusinessPharmacy, biz.ID, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    auth.AccessExpirySeconds(),
		"business":      biz,
	})
}

// BusinessPharmacyMe returns the currently authenticated pharmacy business account's profile.
func BusinessPharmacyMe(c *gin.Context) {
	var biz users.BusinessAccount
	if err := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		First(&biz, middleware.GetBusinessID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business pharmacy account not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"business": biz})
}

type businessPharmacyChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" form:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" form:"new_password" binding:"required"`
}

// BusinessPharmacyChangePassword updates the authenticated pharmacy business password and revokes old tokens.
func BusinessPharmacyChangePassword(c *gin.Context) {
	var req businessPharmacyChangePasswordRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "current_password and new_password are required"})
		return
	}
	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "new_password must be at least 8 characters"})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.First(&biz, middleware.GetBusinessID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business pharmacy account not found"})
		return
	}
	if !auth.CheckPassword(req.CurrentPassword, biz.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := database.DB.Model(&biz).Update("password", hash).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	auth.RevokeUserTokens(middleware.RoleBusinessPharmacy, biz.ID)
	c.JSON(http.StatusOK, gin.H{"message": "password updated"})
}

// BusinessPharmacyLogout revokes the current pharmacy business session tokens and acknowledges logout.
func BusinessPharmacyLogout(c *gin.Context) {
	auth.RevokeUserTokens(middleware.RoleBusinessPharmacy, middleware.GetBusinessID(c))
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

type businessPharmacyForgotPasswordRequest struct {
	Login              string `json:"login" form:"login"`
	Email              string `json:"email" form:"email"`
	Phone              string `json:"phone" form:"phone"`
	PhoneNumber        string `json:"phone_number" form:"phone_number"`
	PrimaryPhoneNumber string `json:"primary_phone_number" form:"primary_phone_number"`
}

// BusinessPharmacyForgotPassword initiates the OTP-based password reset flow for a pharmacy business account.
func BusinessPharmacyForgotPassword(c *gin.Context) {
	var req businessPharmacyForgotPasswordRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login, email, or phone is required"})
		return
	}

	ident := strings.TrimSpace(req.Login)
	if ident == "" {
		ident = strings.TrimSpace(req.Email)
	}
	var phone string
	for _, p := range []string{req.Phone, req.PhoneNumber, req.PrimaryPhoneNumber} {
		if v := strings.TrimSpace(p); v != "" {
			phone = v
			break
		}
	}
	if ident == "" && phone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "login, email, or phone is required"})
		return
	}

	var biz users.BusinessAccount
	q := database.DB.Model(&users.BusinessAccount{}).
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories")
	if ident != "" && phone != "" {
		q = q.Where("LOWER(TRIM(login)) = LOWER(?) OR LOWER(TRIM(email)) = LOWER(?) OR TRIM(primary_phone_number) = ?", ident, ident, phone)
	} else if ident != "" {
		q = q.Where("LOWER(TRIM(login)) = LOWER(?) OR LOWER(TRIM(email)) = LOWER(?)", ident, ident)
	} else {
		q = q.Where("TRIM(primary_phone_number) = ?", phone)
	}

	if err := q.First(&biz).Error; err != nil || !auth.IsPharmacyBusiness(&biz) || strings.TrimSpace(biz.PrimaryPhoneNumber) == "" {
		c.JSON(http.StatusOK, gin.H{
			"message":    "if the account exists, an otp has been sent",
			"expires_in": int(pharmacyResetOTPTTL.Seconds()),
		})
		return
	}

	code, err := auth.SendOTP(database.DB, strings.TrimSpace(biz.PrimaryPhoneNumber), pharmacyResetOTPPurpose, pharmacyResetOTPEntityType, &biz.ID, pharmacyResetOTPTTL)
	if err != nil {
		var rlErr *auth.OTPRateLimitError
		if errors.As(err, &rlErr) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       err.Error(),
				"retry_after": int(rlErr.RetryAfter.Seconds()),
			})
			return
		}
		utils.InternalError(c, err)
		return
	}

	resp := gin.H{
		"message":    "if the account exists, an otp has been sent",
		"expires_in": int(pharmacyResetOTPTTL.Seconds()),
	}
	if strings.EqualFold(os.Getenv("OTP_DEBUG"), "true") {
		resp["otp"] = code
	}
	c.JSON(http.StatusOK, resp)
}

type businessPharmacyVerifyResetOTPRequest struct {
	Login              string `json:"login" form:"login"`
	Email              string `json:"email" form:"email"`
	Phone              string `json:"phone" form:"phone"`
	PhoneNumber        string `json:"phone_number" form:"phone_number"`
	PrimaryPhoneNumber string `json:"primary_phone_number" form:"primary_phone_number"`
	Code               string `json:"code" form:"code"`
	OTP                string `json:"otp" form:"otp"`
}

// BusinessPharmacyVerifyResetOTP verifies the password-reset OTP and issues a single-use reset_token.
func BusinessPharmacyVerifyResetOTP(c *gin.Context) {
	var req businessPharmacyVerifyResetOTPRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone/login and code are required"})
		return
	}

	code := strings.TrimSpace(req.Code)
	if code == "" {
		code = strings.TrimSpace(req.OTP)
	}
	var phone string
	for _, p := range []string{req.Phone, req.PhoneNumber, req.PrimaryPhoneNumber} {
		if v := strings.TrimSpace(p); v != "" {
			phone = v
			break
		}
	}
	ident := strings.TrimSpace(req.Login)
	if ident == "" {
		ident = strings.TrimSpace(req.Email)
	}
	if code == "" || (phone == "" && ident == "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone/login and code are required"})
		return
	}

	var biz users.BusinessAccount
	q := database.DB.Preload("BusinessCategory").Preload("BusinessType").Preload("Categories")
	if phone != "" {
		q = q.Where("TRIM(primary_phone_number) = ?", phone)
	} else {
		q = q.Where("LOWER(TRIM(login)) = LOWER(?) OR LOWER(TRIM(email)) = LOWER(?)", ident, ident)
	}
	if err := q.First(&biz).Error; err != nil || !auth.IsPharmacyBusiness(&biz) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": middleware.OTPFailure()})
		return
	}
	if phone == "" {
		phone = strings.TrimSpace(biz.PrimaryPhoneNumber)
	}

	if _, err := auth.VerifyOTP(database.DB, phone, code, pharmacyResetOTPPurpose, pharmacyResetOTPEntityType); err != nil {
		var rlErr *auth.OTPRateLimitError
		if errors.As(err, &rlErr) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       err.Error(),
				"retry_after": int(rlErr.RetryAfter.Seconds()),
			})
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": middleware.OTPFailure()})
		return
	}

	resetToken, err := auth.CreatePasswordResetToken(middleware.RoleBusinessPharmacy, biz.ID, pharmacyResetOTPTTL)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"reset_token": resetToken,
		"expires_in":  int(pharmacyResetOTPTTL.Seconds()),
	})
}

type businessPharmacyResetPasswordRequest struct {
	ResetToken  string `json:"reset_token" form:"reset_token" binding:"required"`
	NewPassword string `json:"new_password" form:"new_password" binding:"required"`
}

// BusinessPharmacyResetPassword consumes the reset_token, updates the password, and revokes old tokens.
func BusinessPharmacyResetPassword(c *gin.Context) {
	var req businessPharmacyResetPasswordRequest
	if err := utils.BindAny(c, &req); err != nil || strings.TrimSpace(req.ResetToken) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reset_token and new_password are required"})
		return
	}
	if len(req.NewPassword) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "new_password must be at least 8 characters"})
		return
	}

	bizID, err := auth.ConsumePasswordResetToken(middleware.RoleBusinessPharmacy, strings.TrimSpace(req.ResetToken))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}

	var biz users.BusinessAccount
	if err := database.DB.
		Preload("BusinessCategory").
		Preload("BusinessType").
		Preload("Categories").
		First(&biz, bizID).Error; err != nil || !auth.IsPharmacyBusiness(&biz) {
		c.JSON(http.StatusNotFound, gin.H{"error": "business pharmacy account not found"})
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := database.DB.Model(&biz).Update("password", hash).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	auth.RevokeUserTokens(middleware.RoleBusinessPharmacy, biz.ID)
	c.JSON(http.StatusOK, gin.H{"message": "password reset successfully"})
}
