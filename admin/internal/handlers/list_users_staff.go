package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func ListBusinessCategories(c *gin.Context) {
	q := database.DB.Model(&users.BusinessCategory{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyUintParam(c, q, "business_type_id", "business_type")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_service", "is_service")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.BusinessCategory](c, q, "id", "name", "sort_order", "created_at")
}

func ListBusinessTypes(c *gin.Context) {
	q := database.DB.Model(&users.BusinessType{})
	q = applySearchILIKE(q, c.Query("search"), "name", "slug", "description")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_service", "is_service")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.BusinessType](c, q, "id", "name", "sort_order", "created_at")
}

func ListBusinessBranches(c *gin.Context) {
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	q := database.DB.Model(&users.BusinessBranch{}).
		Preload("Business").Preload("Country").Preload("State").Preload("City")
	q = applySearchILIKE(q, c.Query("search"), "name", "code", "phone", "email", "address")
	q = applyUintParam(c, q, "business_id", "business_id")
	if geo.CountryID != nil {
		q = q.Where("country_id = ?", *geo.CountryID)
	} else {
		q = applyUintParam(c, q, "country_id", "country_id")
	}
	if geo.StateID != nil {
		q = q.Where("state_id = ?", *geo.StateID)
	} else {
		q = applyUintParam(c, q, "state_id", "state_id")
	}
	if geo.CityID != nil {
		q = q.Where("city_id = ?", *geo.CityID)
	} else {
		q = applyUintParam(c, q, "city_id", "city_id")
	}
	q = applyBoolParam(c, q, "is_main_branch", "is_main_branch")
	q = applyBoolParam(c, q, "has_delivery", "has_delivery")
	q = applyBoolParam(c, q, "has_pickup", "has_pickup")
	q = applyBoolParam(c, q, "has_dine_in", "has_dine_in")
	q = applyBoolParam(c, q, "is_open", "is_open")
	q = applyBoolParam(c, q, "is_busy", "is_busy")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.BusinessBranch](c, q, "id", "name", "created_at", "updated_at")
}

func ListBusinessEmployees(c *gin.Context) {
	q := database.DB.Model(&users.BusinessEmployee{}).Preload("Business").Preload("Branch")
	q = applySearchILIKE(q, c.Query("search"), "first_name", "last_name", "login", "phone", "email", "code", "custom_role_title")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyUpperInParam(c, q, "role", "role")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_on_shift", "is_on_shift")
	q = applyBoolParam(c, q, "is_on_break", "is_on_break")
	q = applyStrParam(c, q, "language", "language")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.BusinessEmployee](c, q, "id", "first_name", "role", "created_at", "last_login_at")
}

func ListCustomers(c *gin.Context) {
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	q := database.DB.Model(&users.Customer{})
	q = applySearchILIKE(q, c.Query("search"), "first_name", "last_name", "phone", "email", "code", "referral_code")
	if geo.CityID != nil {
		q = q.Where("city_id = ?", *geo.CityID)
	} else {
		q = applyUintParam(c, q, "city_id", "city_id")
	}
	q = applyUintParam(c, q, "referred_by_id", "referred_by_id")
	q = applyUpperInParam(c, q, "gender", "gender")
	q = applyStrParam(c, q, "language", "language")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyBoolParam(c, q, "is_verified", "is_verified")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.Customer](c, q, "id", "first_name", "last_name", "phone", "created_at")
}

func ListDeliveryAgents(c *gin.Context) {
	geo, err := resolveGeoFilter(c, database.DB)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	q := geo.applyToDeliveryAgentQuery(database.DB, database.DB.Model(&users.DeliveryAgent{}).Preload("Business").Preload("Country").Preload("City"))
	q = applySearchILIKE(q, c.Query("search"), "name", "login", "phone_number", "email", "code", "vehicle_number", "vehicle_model")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyStrParam(c, q, "status", "status")
	q = applyStrParam(c, q, "vehicle_type", "vehicle_type")
	q = applyUpperInParam(c, q, "subscription_type", "subscription_type")
	q = applyBoolParam(c, q, "is_available", "is_available")
	q = applyFloatRangeParams(c, q, "min_rating", "max_rating", "rating")
	q = applyFloatRangeParams(c, q, "min_salary", "max_salary", "salary_amount")
	if nearStr := strings.TrimSpace(c.Query("near_expiry_days")); nearStr != "" {
		if days, err := strconv.Atoi(nearStr); err == nil && days > 0 {
			now := time.Now().UTC()
			deadline := now.AddDate(0, 0, days)
			q = q.Where("(id_card_expires_at >= ? AND id_card_expires_at <= ?) OR (license_expires_at >= ? AND license_expires_at <= ?)", now, deadline, now, deadline)
		}
	}
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.DeliveryAgent](c, q, "id", "name", "status", "rating", "salary_amount", "created_at")
}

func ListUserAddresses(c *gin.Context) {
	q := database.DB.Model(&users.UserAddress{})
	q = applySearchILIKE(q, c.Query("search"), "label", "address", "building", "apartment", "contact_name", "contact_phone")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyUintParam(c, q, "city_id", "city_id")
	q = applyBoolParam(c, q, "is_default", "is_default")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.UserAddress](c, q, "id", "label", "created_at")
}

func ListCustomerDevices(c *gin.Context) {
	q := database.DB.Model(&users.CustomerDevice{})
	q = applySearchILIKE(q, c.Query("search"), "device_id", "device_name", "platform", "app_version")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyStrParam(c, q, "platform", "platform")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.CustomerDevice](c, q, "id", "created_at", "last_seen_at")
}

func ListFamilyMembers(c *gin.Context) {
	q := database.DB.Model(&users.FamilyMember{})
	q = applySearchILIKE(q, c.Query("search"), "first_name", "last_name", "phone", "relation")
	q = applyUintParam(c, q, "customer_id", "customer_id")
	q = applyStrParam(c, q, "relation", "relation")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.FamilyMember](c, q, "id", "first_name", "last_name", "created_at")
}

func ListSharedAddresses(c *gin.Context) {
	q := database.DB.Model(&users.SharedAddress{})
	q = applyUintParam(c, q, "address_id", "address_id")
	q = applyUintParam(c, q, "owner_id", "owner_id")
	q = applyUintParam(c, q, "shared_with_id", "shared_with_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.SharedAddress](c, q, "id", "created_at")
}

func ListEmployeeShifts(c *gin.Context) {
	q := database.DB.Model(&users.EmployeeShift{})
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "started_at")
	utils.RespondPaginated[users.EmployeeShift](c, q, "id", "started_at", "ended_at", "discrepancy", "created_at")
}

func ListEmployeeBreaks(c *gin.Context) {
	q := database.DB.Model(&users.EmployeeBreak{})
	q = applyUintParam(c, q, "shift_id", "shift_id")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyCreatedRangeParams(c, q, "started_at")
	utils.RespondPaginated[users.EmployeeBreak](c, q, "id", "started_at", "ended_at", "created_at")
}

func ListEmployeeDevices(c *gin.Context) {
	q := database.DB.Model(&users.EmployeeDevice{})
	q = applySearchILIKE(q, c.Query("search"), "device_name")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	if revoked := strings.TrimSpace(c.Query("revoked")); revoked != "" {
		if revoked == "true" || revoked == "1" {
			q = q.Where("revoked_at IS NOT NULL")
		} else {
			q = q.Where("revoked_at IS NULL")
		}
	}
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.EmployeeDevice](c, q, "id", "last_seen_at", "created_at")
}

func ListEmployeeOfflineEvents(c *gin.Context) {
	q := database.DB.Model(&users.EmployeeOfflineEvent{})
	q = applySearchILIKE(q, c.Query("search"), "event_type")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyStrParam(c, q, "event_type", "event_type")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "occurred_at")
	utils.RespondPaginated[users.EmployeeOfflineEvent](c, q, "id", "occurred_at", "status", "created_at")
}

func ListDiningTables(c *gin.Context) {
	q := database.DB.Model(&users.DiningTable{})
	q = applySearchILIKE(q, c.Query("search"), "number", "name", "section")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyStrParam(c, q, "section", "section")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.DiningTable](c, q, "id", "number", "name", "status", "created_at")
}

func ListKitchenStations(c *gin.Context) {
	q := database.DB.Model(&users.KitchenStation{})
	q = applySearchILIKE(q, c.Query("search"), "code", "name")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyBoolParam(c, q, "is_paused", "is_paused")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.KitchenStation](c, q, "id", "name", "sort_order", "created_at")
}

func ListCashDrawerSessions(c *gin.Context) {
	q := database.DB.Model(&users.CashDrawerSession{})
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "branch_id", "branch_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "opened_at")
	utils.RespondPaginated[users.CashDrawerSession](c, q, "id", "opened_at", "closed_at", "discrepancy", "created_at")
}

func ListCashDrawerEvents(c *gin.Context) {
	q := database.DB.Model(&users.CashDrawerEvent{})
	q = applySearchILIKE(q, c.Query("search"), "note", "kind")
	q = applyUintParam(c, q, "session_id", "session_id")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUpperInParam(c, q, "kind", "kind")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.CashDrawerEvent](c, q, "id", "kind", "amount", "created_at")
}

func ListOperatorCallbacks(c *gin.Context) {
	q := database.DB.Model(&users.OperatorCallback{})
	q = applySearchILIKE(q, c.Query("search"), "customer_phone", "customer_name", "note")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.OperatorCallback](c, q, "id", "status", "call_back_at", "created_at")
}

func ListManagerApprovals(c *gin.Context) {
	q := database.DB.Model(&users.ManagerApproval{})
	q = applySearchILIKE(q, c.Query("search"), "reason", "kind")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "requester_id", "requester_id")
	q = applyUintParam(c, q, "approver_id", "approver_id")
	q = applyUintParam(c, q, "order_id", "order_id")
	q = applyUpperInParam(c, q, "kind", "kind")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.ManagerApproval](c, q, "id", "kind", "amount", "status", "created_at")
}

func ListLoyaltyPrograms(c *gin.Context) {
	q := database.DB.Model(&users.LoyaltyProgram{})
	q = applySearchILIKE(q, c.Query("search"), "title")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.LoyaltyProgram](c, q, "id", "threshold", "reward_amount", "created_at")
}

func ListPreferredLogistics(c *gin.Context) {
	q := database.DB.Model(&users.PreferredLogistics{})
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyUintParam(c, q, "logistics_business_id", "logistics_business_id")
	q = applyBoolParam(c, q, "is_active", "is_active")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.PreferredLogistics](c, q, "id", "sort_order", "created_at")
}

func ListSupportTicketReplies(c *gin.Context) {
	q := database.DB.Model(&users.SupportTicketReply{})
	q = applySearchILIKE(q, c.Query("search"), "body")
	q = applyUintParam(c, q, "ticket_id", "ticket_id")
	q = applyUpperInParam(c, q, "author_type", "author_type")
	q = applyUintParam(c, q, "author_id", "author_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.SupportTicketReply](c, q, "id", "created_at")
}

func ListPayrollRuns(c *gin.Context) {
	q := database.DB.Model(&users.PayrollRun{})
	q = applySearchILIKE(q, c.Query("search"), "period", "memo")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyStrParam(c, q, "period", "period")
	q = applyFloatRangeParams(c, q, "min_total", "max_total", "total")
	q = applyCreatedRangeParams(c, q, "paid_at")
	utils.RespondPaginated[users.PayrollRun](c, q, "id", "period", "total", "paid_at", "created_at")
}

func ListPayrollItems(c *gin.Context) {
	q := database.DB.Model(&users.PayrollItem{})
	q = applySearchILIKE(q, c.Query("search"), "memo")
	q = applyUintParam(c, q, "run_id", "run_id")
	q = applyUintParam(c, q, "employee_id", "employee_id")
	q = applyFloatRangeParams(c, q, "min_amount", "max_amount", "amount")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.PayrollItem](c, q, "id", "amount", "created_at")
}

func ListMerchantBroadcasts(c *gin.Context) {
	q := database.DB.Model(&users.MerchantBroadcast{})
	q = applySearchILIKE(q, c.Query("search"), "title", "body")
	q = applyUintParam(c, q, "business_id", "business_id")
	q = applyCreatedRangeParams(c, q, "sent_at")
	utils.RespondPaginated[users.MerchantBroadcast](c, q, "id", "sent_count", "sent_at", "created_at")
}

func ListB2BCartItems(c *gin.Context) {
	q := database.DB.Model(&users.B2BCartItem{})
	q = applySearchILIKE(q, c.Query("search"), "notes")
	q = applyUintParam(c, q, "buyer_business_id", "buyer_business_id")
	q = applyUintParam(c, q, "product_id", "product_id")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.B2BCartItem](c, q, "id", "quantity", "created_at")
}

func ListB2BRFQs(c *gin.Context) {
	q := database.DB.Model(&users.B2BRFQ{})
	q = applySearchILIKE(q, c.Query("search"), "note")
	q = applyUintParam(c, q, "buyer_business_id", "buyer_business_id")
	q = applyUintParam(c, q, "supplier_business_id", "supplier_business_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.B2BRFQ](c, q, "id", "status", "created_at")
}

func ListB2BOffers(c *gin.Context) {
	q := database.DB.Model(&users.B2BOffer{})
	q = applySearchILIKE(q, c.Query("search"), "note")
	q = applyUintParam(c, q, "rfq_id", "rfq_id")
	q = applyUintParam(c, q, "supplier_business_id", "supplier_business_id")
	q = applyUpperInParam(c, q, "status", "status")
	q = applyCreatedRangeParams(c, q, "created_at")
	utils.RespondPaginated[users.B2BOffer](c, q, "id", "status", "valid_until", "created_at")
}
