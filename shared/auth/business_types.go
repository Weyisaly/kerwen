package auth

import (
	"caravan/shared/pkg/models/users"
	"strings"
)

func containsCafeKeyword(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	for _, kw := range []string{"cafe", "restaurant", "coffee", "food", "bistro", "bakery", "dining"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// IsCafeBusiness reports whether the BusinessAccount is scoped to the cafe/restaurant service.
func IsCafeBusiness(biz *users.BusinessAccount) bool {
	if biz == nil || biz.IsLogistics {
		return false
	}
	if strings.EqualFold(biz.UserRole, "business_cafe") || strings.EqualFold(biz.UserRole, "cafe") {
		return true
	}
	if biz.BusinessType != nil && (containsCafeKeyword(biz.BusinessType.Slug) || containsCafeKeyword(biz.BusinessType.Name)) {
		return true
	}
	if biz.BusinessCategory != nil && (containsCafeKeyword(biz.BusinessCategory.Slug) || containsCafeKeyword(biz.BusinessCategory.Name)) {
		return true
	}
	for _, cat := range biz.Categories {
		if containsCafeKeyword(cat.Slug) || containsCafeKeyword(cat.Name) {
			return true
		}
	}
	return false
}

func containsPharmacyKeyword(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	for _, kw := range []string{"pharmacy", "drugstore", "chemist", "medicine", "drug", "apothecary"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// IsPharmacyBusiness reports whether the BusinessAccount is scoped to the pharmacy service.
func IsPharmacyBusiness(biz *users.BusinessAccount) bool {
	if biz == nil || biz.IsLogistics {
		return false
	}
	if strings.EqualFold(biz.UserRole, "business_pharmacy") || strings.EqualFold(biz.UserRole, "pharmacy") {
		return true
	}
	if biz.BusinessType != nil && (containsPharmacyKeyword(biz.BusinessType.Slug) || containsPharmacyKeyword(biz.BusinessType.Name)) {
		return true
	}
	if biz.BusinessCategory != nil && (containsPharmacyKeyword(biz.BusinessCategory.Slug) || containsPharmacyKeyword(biz.BusinessCategory.Name)) {
		return true
	}
	for _, cat := range biz.Categories {
		if containsPharmacyKeyword(cat.Slug) || containsPharmacyKeyword(cat.Name) {
			return true
		}
	}
	return false
}

// IsLogisticBusiness reports whether the BusinessAccount is scoped to the logistics service.
func IsLogisticBusiness(biz *users.BusinessAccount) bool {
	if biz == nil {
		return false
	}
	return biz.IsLogistics ||
		strings.EqualFold(biz.UserRole, "business_logistic") ||
		strings.EqualFold(biz.UserRole, "logistic")
}

// IsDeliveryAgentActive reports whether a delivery agent account is permitted to authenticate.
func IsDeliveryAgentActive(agent *users.DeliveryAgent) bool {
	if agent == nil {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(agent.Status))
	return status != "suspended" && status != "inactive" && status != "blocked"
}
