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
	"gorm.io/gorm"
)

const customerOTPPurpose = "LOGIN"
const customerOTPEntityType = "CUSTOMER"
const customerOTPTTL = 5 * time.Minute

type customerSendOTPRequest struct {
	Phone       string `json:"phone" form:"phone"`
	PhoneNumber string `json:"phone_number" form:"phone_number"`
}

func (r customerSendOTPRequest) resolvedPhone() string {
	if p := strings.TrimSpace(r.Phone); p != "" {
		return p
	}
	return strings.TrimSpace(r.PhoneNumber)
}

// CustomerSendOTP generates and stores a 6-digit OTP for passwordless customer authentication.
func CustomerSendOTP(c *gin.Context) {
	var req customerSendOTPRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone is required"})
		return
	}

	phone := req.resolvedPhone()
	if phone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone is required"})
		return
	}

	var entityID *uint
	var existing users.Customer
	if err := database.DB.Select("id", "is_active").Where("phone = ?", phone).First(&existing).Error; err == nil {
		if !existing.IsActive {
			c.JSON(http.StatusForbidden, gin.H{"error": "customer account is disabled"})
			return
		}
		entityID = &existing.ID
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.InternalError(c, err)
		return
	}

	code, err := auth.SendOTP(database.DB, phone, customerOTPPurpose, customerOTPEntityType, entityID, customerOTPTTL)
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
		"message":    "otp sent",
		"expires_in": int(customerOTPTTL.Seconds()),
	}
	if strings.EqualFold(os.Getenv("OTP_DEBUG"), "true") {
		resp["otp"] = code
	}
	c.JSON(http.StatusOK, resp)
}

type customerVerifyOTPRequest struct {
	Phone        string `json:"phone" form:"phone"`
	PhoneNumber  string `json:"phone_number" form:"phone_number"`
	Code         string `json:"code" form:"code"`
	OTP          string `json:"otp" form:"otp"`
	FirstName    string `json:"first_name" form:"first_name"`
	LastName     string `json:"last_name" form:"last_name"`
	Language     string `json:"language" form:"language"`
	ReferralCode string `json:"referral_code" form:"referral_code"`
}

func (r customerVerifyOTPRequest) resolvedPhone() string {
	if p := strings.TrimSpace(r.Phone); p != "" {
		return p
	}
	return strings.TrimSpace(r.PhoneNumber)
}

func (r customerVerifyOTPRequest) resolvedCode() string {
	if c := strings.TrimSpace(r.Code); c != "" {
		return c
	}
	return strings.TrimSpace(r.OTP)
}

// CustomerVerifyOTP verifies the OTP code, logs in or auto-registers the customer,
// and returns JWT access and refresh tokens.
func CustomerVerifyOTP(c *gin.Context) {
	var req customerVerifyOTPRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone and code are required"})
		return
	}

	phone := req.resolvedPhone()
	code := req.resolvedCode()
	if phone == "" || code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "phone and code are required"})
		return
	}

	if _, err := auth.VerifyOTP(database.DB, phone, code, customerOTPPurpose, customerOTPEntityType); err != nil {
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

	var customer users.Customer
	isNewUser := false
	err := database.DB.Where("phone = ?", phone).First(&customer).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		lang := strings.TrimSpace(req.Language)
		if lang == "" {
			lang = "tk"
		}
		customer = users.Customer{
			Phone:      phone,
			FirstName:  strings.TrimSpace(req.FirstName),
			LastName:   strings.TrimSpace(req.LastName),
			Language:   lang,
			IsActive:   true,
			IsVerified: true,
		}
		if refCode := strings.TrimSpace(req.ReferralCode); refCode != "" {
			var referrer users.Customer
			if refErr := database.DB.Select("id").Where("referral_code = ?", strings.ToUpper(refCode)).First(&referrer).Error; refErr == nil {
				customer.ReferredByID = &referrer.ID
			}
		}
		if err := database.DB.Create(&customer).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		isNewUser = true
	} else if err != nil {
		utils.InternalError(c, err)
		return
	} else {
		if !customer.IsActive {
			c.JSON(http.StatusForbidden, gin.H{"error": "customer account is disabled"})
			return
		}
		if !customer.IsVerified {
			if err := database.DB.Model(&customer).Update("is_verified", true).Error; err == nil {
				customer.IsVerified = true
			}
		}
	}

	access, refresh, err := auth.GenerateTokens(customer.ID, middleware.RoleUser, 0, nil)
	if err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    auth.AccessExpirySeconds(),
		"customer":      customer,
		"is_new_user":   isNewUser,
	})
}

// CustomerMe returns the currently authenticated customer's profile.
func CustomerMe(c *gin.Context) {
	var customer users.Customer
	if err := database.DB.Preload("Addresses").First(&customer, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"customer": customer})
}

type customerUpdateProfileRequest struct {
	FirstName *string    `json:"first_name" form:"first_name"`
	LastName  *string    `json:"last_name" form:"last_name"`
	Email     *string    `json:"email" form:"email"`
	Avatar    *string    `json:"avatar" form:"avatar"`
	BirthDate *time.Time `json:"birth_date" form:"birth_date"`
	Gender    *string    `json:"gender" form:"gender"`
	PushToken *string    `json:"push_token" form:"push_token"`
	Language  *string    `json:"language" form:"language"`
	CityID    *uint      `json:"city_id" form:"city_id"`
}

// CustomerUpdateMe updates the authenticated customer's profile fields.
func CustomerUpdateMe(c *gin.Context) {
	var req customerUpdateProfileRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var customer users.Customer
	if err := database.DB.First(&customer, middleware.GetUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}

	updates := map[string]any{}
	if req.FirstName != nil {
		updates["first_name"] = strings.TrimSpace(*req.FirstName)
	}
	if req.LastName != nil {
		updates["last_name"] = strings.TrimSpace(*req.LastName)
	}
	if req.Email != nil {
		updates["email"] = strings.TrimSpace(*req.Email)
	}
	if req.Avatar != nil {
		updates["avatar"] = strings.TrimSpace(*req.Avatar)
	}
	if req.BirthDate != nil {
		updates["birth_date"] = req.BirthDate
	}
	if req.Gender != nil {
		updates["gender"] = strings.ToUpper(strings.TrimSpace(*req.Gender))
	}
	if req.PushToken != nil {
		updates["push_token"] = strings.TrimSpace(*req.PushToken)
	}
	if req.Language != nil {
		updates["language"] = strings.TrimSpace(*req.Language)
	}
	if req.CityID != nil {
		updates["city_id"] = req.CityID
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&customer).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		if err := database.DB.First(&customer, customer.ID).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"customer": customer})
}

// CustomerLogout revokes the current customer session tokens and acknowledges logout.
func CustomerLogout(c *gin.Context) {
	auth.RevokeUserTokens(middleware.RoleUser, middleware.GetUserID(c))
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}
