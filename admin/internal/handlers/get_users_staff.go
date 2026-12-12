package handlers

import (
	"caravan/pkg/models/users"

	"github.com/gin-gonic/gin"
)

func GetBusinessCategory(c *gin.Context)     { getModelByID[users.BusinessCategory](c) }
func GetBusinessType(c *gin.Context)         { getModelByID[users.BusinessType](c) }
func GetBusinessBranch(c *gin.Context)       { getModelByID[users.BusinessBranch](c, "Business", "Country", "State", "City", "District", "Street", "Village") }
func GetBusinessEmployee(c *gin.Context)     { getModelByID[users.BusinessEmployee](c, "Business", "Branch") }
func GetCustomer(c *gin.Context)             { getModelByID[users.Customer](c, "Addresses") }
func GetDeliveryAgent(c *gin.Context)        { getModelByID[users.DeliveryAgent](c, "Business", "Country", "City") }
func GetUserAddress(c *gin.Context)          { getModelByID[users.UserAddress](c) }
func GetCustomerDevice(c *gin.Context)       { getModelByID[users.CustomerDevice](c) }
func GetFamilyMember(c *gin.Context)         { getModelByID[users.FamilyMember](c) }
func GetSharedAddress(c *gin.Context)        { getModelByID[users.SharedAddress](c) }
func GetEmployeeShift(c *gin.Context)        { getModelByID[users.EmployeeShift](c) }
func GetEmployeeBreak(c *gin.Context)        { getModelByID[users.EmployeeBreak](c) }
func GetEmployeeDevice(c *gin.Context)       { getModelByID[users.EmployeeDevice](c) }
func GetEmployeeOfflineEvent(c *gin.Context) { getModelByID[users.EmployeeOfflineEvent](c) }
func GetDiningTable(c *gin.Context)          { getModelByID[users.DiningTable](c) }
func GetKitchenStation(c *gin.Context)       { getModelByID[users.KitchenStation](c) }
func GetCashDrawerSession(c *gin.Context)    { getModelByID[users.CashDrawerSession](c) }
func GetCashDrawerEvent(c *gin.Context)      { getModelByID[users.CashDrawerEvent](c) }
func GetOperatorCallback(c *gin.Context)     { getModelByID[users.OperatorCallback](c) }
func GetManagerApproval(c *gin.Context)      { getModelByID[users.ManagerApproval](c) }
func GetLoyaltyProgram(c *gin.Context)       { getModelByID[users.LoyaltyProgram](c) }
func GetPreferredLogistics(c *gin.Context)   { getModelByID[users.PreferredLogistics](c) }
func GetSupportTicketReply(c *gin.Context)   { getModelByID[users.SupportTicketReply](c) }
func GetPayrollRun(c *gin.Context)           { getModelByID[users.PayrollRun](c) }
func GetPayrollItem(c *gin.Context)          { getModelByID[users.PayrollItem](c) }
func GetMerchantBroadcast(c *gin.Context)    { getModelByID[users.MerchantBroadcast](c) }
func GetB2BCartItem(c *gin.Context)          { getModelByID[users.B2BCartItem](c) }
func GetB2BRFQ(c *gin.Context)               { getModelByID[users.B2BRFQ](c) }
func GetB2BOffer(c *gin.Context)             { getModelByID[users.B2BOffer](c) }
