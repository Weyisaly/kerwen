package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

func UpdateBusinessCategory(c *gin.Context) {
	var item users.BusinessCategory
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business category not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateBusinessType(c *gin.Context) {
	var item users.BusinessType
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "business type not found"})
		return
	}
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateBusinessBranch(c *gin.Context) {
	updateModelSimple[users.BusinessBranch](c)
}

func UpdateBusinessEmployee(c *gin.Context) {
	var item users.BusinessEmployee
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "employee not found"})
		return
	}
	oldPass := item.Password
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := applyOptionalPasswordUpdate(c, oldPass, &item.Password); err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := uploadImageField(c, &item.Avatar, "employees/avatars", "avatar_file", "avatar"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid avatar image: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateCustomer(c *gin.Context) {
	var item users.Customer
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}
	oldPass := item.Password
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := applyOptionalPasswordUpdate(c, oldPass, &item.Password); err != nil {
		utils.InternalError(c, err)
		return
	}
	if err := uploadImageField(c, &item.Avatar, "customers/avatars", "avatar_file", "avatar"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid avatar image: " + err.Error()})
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateDeliveryAgent(c *gin.Context) {
	var item users.DeliveryAgent
	if err := database.DB.First(&item, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "delivery_agent agent not found"})
		return
	}
	oldPass := item.Password
	if err := utils.BindAny(c, &item); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := applyOptionalPasswordUpdate(c, oldPass, &item.Password); err != nil {
		utils.InternalError(c, err)
		return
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
	if err := database.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func UpdateUserAddress(c *gin.Context)          { updateModelSimple[users.UserAddress](c) }
func UpdateCustomerDevice(c *gin.Context)       { updateModelSimple[users.CustomerDevice](c) }
func UpdateFamilyMember(c *gin.Context)         { updateModelSimple[users.FamilyMember](c) }
func UpdateSharedAddress(c *gin.Context)        { updateModelSimple[users.SharedAddress](c) }
func UpdateEmployeeShift(c *gin.Context)        { updateModelSimple[users.EmployeeShift](c) }
func UpdateEmployeeBreak(c *gin.Context)        { updateModelSimple[users.EmployeeBreak](c) }
func UpdateEmployeeDevice(c *gin.Context)       { updateModelSimple[users.EmployeeDevice](c) }
func UpdateEmployeeOfflineEvent(c *gin.Context) { updateModelSimple[users.EmployeeOfflineEvent](c) }
func UpdateDiningTable(c *gin.Context)          { updateModelSimple[users.DiningTable](c) }
func UpdateKitchenStation(c *gin.Context)       { updateModelSimple[users.KitchenStation](c) }
func UpdateCashDrawerSession(c *gin.Context)    { updateModelSimple[users.CashDrawerSession](c) }
func UpdateCashDrawerEvent(c *gin.Context)      { updateModelSimple[users.CashDrawerEvent](c) }
func UpdateOperatorCallback(c *gin.Context)     { updateModelSimple[users.OperatorCallback](c) }
func UpdateManagerApproval(c *gin.Context)      { updateModelSimple[users.ManagerApproval](c) }
func UpdateLoyaltyProgram(c *gin.Context)       { updateModelSimple[users.LoyaltyProgram](c) }
func UpdatePreferredLogistics(c *gin.Context)   { updateModelSimple[users.PreferredLogistics](c) }
func UpdateSupportTicketReply(c *gin.Context)   { updateModelSimple[users.SupportTicketReply](c) }
func UpdatePayrollRun(c *gin.Context)           { updateModelSimple[users.PayrollRun](c) }
func UpdatePayrollItem(c *gin.Context)          { updateModelSimple[users.PayrollItem](c) }
func UpdateMerchantBroadcast(c *gin.Context)    { updateModelSimple[users.MerchantBroadcast](c) }
func UpdateB2BCartItem(c *gin.Context)          { updateModelSimple[users.B2BCartItem](c) }
func UpdateB2BRFQ(c *gin.Context)               { updateModelSimple[users.B2BRFQ](c) }
func UpdateB2BOffer(c *gin.Context)             { updateModelSimple[users.B2BOffer](c) }
