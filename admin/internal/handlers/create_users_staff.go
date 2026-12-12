package handlers

import (
	"caravan/shared/auth"
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

func CreateBusinessCategory(c *gin.Context) {
	var item users.BusinessCategory
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "categories/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "categories", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateBusinessType(c *gin.Context) {
	var item users.BusinessType
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Icon, "business-types/icons", "icon_file", "icon"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid icon image: " + err.Error()})
		return
	}
	if err := uploadImageField(c, &item.Image, "business-types", "image_file", "image"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateBusinessBranch(c *gin.Context) {
	createModelSimple[users.BusinessBranch](c)
}

func CreateBusinessEmployee(c *gin.Context) {
	var item users.BusinessEmployee
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if pw := c.PostForm("password"); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		item.Password = hash
	}
	if err := uploadImageField(c, &item.Avatar, "employees/avatars", "avatar_file", "avatar"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid avatar image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateCustomer(c *gin.Context) {
	var item users.Customer
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if pw := c.PostForm("password"); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		item.Password = hash
	}
	if err := uploadImageField(c, &item.Avatar, "customers/avatars", "avatar_file", "avatar"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid avatar image: " + err.Error()})
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateDeliveryAgent(c *gin.Context) {
	var item users.DeliveryAgent
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if pw := c.PostForm("password"); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			utils.InternalError(c, err)
			return
		}
		item.Password = hash
	}
	imgFields := []struct {
		dst    *string
		subDir string
		keys   []string
	}{
		{&item.Avatar, "drivers/avatars", []string{"avatar_file", "avatar"}},
		{&item.IDCardImage, "drivers/documents", []string{"id_card_image_file", "id_card_image"}},
		{&item.DrivingLicenseImage, "drivers/documents", []string{"driving_license_image_file", "driving_license_image"}},
		{&item.LicenseImage, "drivers/documents", []string{"license_image_file", "license_image"}},
		{&item.VehicleImage, "drivers/vehicles", []string{"vehicle_image_file", "vehicle_image"}},
		{&item.ChecklistPhoto, "drivers/checklist", []string{"checklist_photo_file", "checklist_photo"}},
	}
	for _, f := range imgFields {
		if err := uploadImageField(c, f.dst, f.subDir, f.keys...); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image upload: " + err.Error()})
			return
		}
	}
	if err := database.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func CreateUserAddress(c *gin.Context)          { createModelSimple[users.UserAddress](c) }
func CreateCustomerDevice(c *gin.Context)       { createModelSimple[users.CustomerDevice](c) }
func CreateFamilyMember(c *gin.Context)         { createModelSimple[users.FamilyMember](c) }
func CreateSharedAddress(c *gin.Context)        { createModelSimple[users.SharedAddress](c) }
func CreateEmployeeShift(c *gin.Context)        { createModelSimple[users.EmployeeShift](c) }
func CreateEmployeeBreak(c *gin.Context)        { createModelSimple[users.EmployeeBreak](c) }
func CreateEmployeeDevice(c *gin.Context)       { createModelSimple[users.EmployeeDevice](c) }
func CreateEmployeeOfflineEvent(c *gin.Context) { createModelSimple[users.EmployeeOfflineEvent](c) }
func CreateDiningTable(c *gin.Context)          { createModelSimple[users.DiningTable](c) }
func CreateKitchenStation(c *gin.Context)       { createModelSimple[users.KitchenStation](c) }
func CreateCashDrawerSession(c *gin.Context)    { createModelSimple[users.CashDrawerSession](c) }
func CreateCashDrawerEvent(c *gin.Context)      { createModelSimple[users.CashDrawerEvent](c) }
func CreateOperatorCallback(c *gin.Context)     { createModelSimple[users.OperatorCallback](c) }
func CreateManagerApproval(c *gin.Context)      { createModelSimple[users.ManagerApproval](c) }
func CreateLoyaltyProgram(c *gin.Context)       { createModelSimple[users.LoyaltyProgram](c) }
func CreatePreferredLogistics(c *gin.Context)   { createModelSimple[users.PreferredLogistics](c) }
func CreateSupportTicketReply(c *gin.Context)   { createModelSimple[users.SupportTicketReply](c) }
func CreatePayrollRun(c *gin.Context)           { createModelSimple[users.PayrollRun](c) }
func CreatePayrollItem(c *gin.Context)          { createModelSimple[users.PayrollItem](c) }
func CreateMerchantBroadcast(c *gin.Context)    { createModelSimple[users.MerchantBroadcast](c) }
func CreateB2BCartItem(c *gin.Context)          { createModelSimple[users.B2BCartItem](c) }
func CreateB2BRFQ(c *gin.Context)               { createModelSimple[users.B2BRFQ](c) }
func CreateB2BOffer(c *gin.Context)             { createModelSimple[users.B2BOffer](c) }
