package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/notifications"
	"caravan/shared/pkg/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ==================================================================
// GET-ONLY Reference Data Handlers
//
// Countries, States, Cities, Districts, Villages, Streets, Locations,
// Currencies, CurrencyRates, Notifications, NotificationPreferences.
//
// Location/currency endpoints are public reference data (no auth required
// for listing), while notification endpoints require Bearer auth and are
// scoped to the authenticated business.
// ==================================================================

// ------------------------------------------------------------------
// COUNTRIES
// ------------------------------------------------------------------

// VendorCountryList returns all active countries.
func VendorCountryList(c *gin.Context) {
	q := database.DB.Model(&location.Country{}).Where("is_active = ?", true)
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR code ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Country](c, q, "name", "code", "created_at")
}

// VendorCountryGet returns a single country by ID.
func VendorCountryGet(c *gin.Context) {
	var country location.Country
	if err := database.DB.First(&country, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "country not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": country})
}

// ------------------------------------------------------------------
// STATES
// ------------------------------------------------------------------

// VendorStateList returns all active states, optionally filtered by country.
func VendorStateList(c *gin.Context) {
	q := database.DB.Model(&location.State{}).Where("is_active = ?", true)
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR code ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.State](c, q, "name", "code", "created_at")
}

// VendorStateGet returns a single state by ID.
func VendorStateGet(c *gin.Context) {
	var state location.State
	if err := database.DB.First(&state, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "state not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": state})
}

// ------------------------------------------------------------------
// CITIES
// ------------------------------------------------------------------

// VendorCityList returns all active cities, optionally filtered by country/state.
func VendorCityList(c *gin.Context) {
	q := database.DB.Model(&location.City{}).Where("is_active = ?", true)
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}
	if stateID := c.Query("state_id"); stateID != "" {
		q = q.Where("state_id = ?", stateID)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR postal_code ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.City](c, q, "name", "postal_code", "created_at")
}

// VendorCityGet returns a single city by ID.
func VendorCityGet(c *gin.Context) {
	var city location.City
	if err := database.DB.First(&city, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "city not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": city})
}

// ------------------------------------------------------------------
// DISTRICTS
// ------------------------------------------------------------------

// VendorDistrictList returns all active districts, optionally filtered by state/city.
func VendorDistrictList(c *gin.Context) {
	q := database.DB.Model(&location.District{}).Where("is_active = ?", true)
	if stateID := c.Query("state_id"); stateID != "" {
		q = q.Where("state_id = ?", stateID)
	}
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ?", like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.District](c, q, "name", "created_at")
}

// VendorDistrictGet returns a single district by ID.
func VendorDistrictGet(c *gin.Context) {
	var district location.District
	if err := database.DB.First(&district, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "district not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": district})
}

// ------------------------------------------------------------------
// VILLAGES
// ------------------------------------------------------------------

// VendorVillageList returns all active villages, optionally filtered by district.
func VendorVillageList(c *gin.Context) {
	q := database.DB.Model(&location.Village{}).Where("is_active = ?", true)
	if districtID := c.Query("district_id"); districtID != "" {
		q = q.Where("district_id = ?", districtID)
	}
	if villageType := c.Query("type"); villageType != "" {
		q = q.Where("type = ?", villageType)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR code ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Village](c, q, "name", "code", "type", "created_at")
}

// VendorVillageGet returns a single village by ID.
func VendorVillageGet(c *gin.Context) {
	var village location.Village
	if err := database.DB.First(&village, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "village not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": village})
}

// ------------------------------------------------------------------
// STREETS
// ------------------------------------------------------------------

// VendorStreetList returns all active streets, optionally filtered by city.
func VendorStreetList(c *gin.Context) {
	q := database.DB.Model(&location.Street{}).Where("is_active = ?", true)
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR district_name ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Street](c, q, "name", "district_name", "created_at")
}

// VendorStreetGet returns a single street by ID.
func VendorStreetGet(c *gin.Context) {
	var street location.Street
	if err := database.DB.First(&street, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "street not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": street})
}

// ------------------------------------------------------------------
// LOCATIONS
// ------------------------------------------------------------------

// VendorLocationList returns all active locations, optionally filtered by city.
func VendorLocationList(c *gin.Context) {
	q := database.DB.Model(&location.Location{}).Where("is_active = ?", true)
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR location_name ILIKE ?", like, like)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Location](c, q, "name", "location_name", "created_at")
}

// VendorLocationGet returns a single location by ID.
func VendorLocationGet(c *gin.Context) {
	var loc location.Location
	if err := database.DB.First(&loc, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "location not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": loc})
}

// ------------------------------------------------------------------
// CURRENCIES
// ------------------------------------------------------------------

// VendorCurrencyList returns all active currencies.
func VendorCurrencyList(c *gin.Context) {
	q := database.DB.Model(&location.Currency{}).Where("is_active = ?", true)
	search := strings.TrimSpace(c.Query("search"))
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR code ILIKE ? OR symbol ILIKE ?", like, like, like)
	}
	q = q.Order("code ASC")
	utils.RespondPaginated[location.Currency](c, q, "code", "name", "created_at")
}

// VendorCurrencyGet returns a single currency by ID.
func VendorCurrencyGet(c *gin.Context) {
	var currency location.Currency
	if err := database.DB.First(&currency, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "currency not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": currency})
}

// ------------------------------------------------------------------
// CURRENCY RATES
// ------------------------------------------------------------------

// VendorCurrencyRateList returns all active currency rates, optionally
// filtered by from_currency / to_currency.
func VendorCurrencyRateList(c *gin.Context) {
	q := database.DB.Model(&location.CurrencyRate{}).Where("is_active = ?", true)
	if from := c.Query("from_currency"); from != "" {
		q = q.Where("from_currency = ?", strings.ToUpper(from))
	}
	if to := c.Query("to_currency"); to != "" {
		q = q.Where("to_currency = ?", strings.ToUpper(to))
	}
	q = q.Order("from_currency ASC, to_currency ASC")
	utils.RespondPaginated[location.CurrencyRate](c, q, "from_currency", "to_currency", "rate", "created_at")
}

// VendorCurrencyRateGet returns a single currency rate by ID.
func VendorCurrencyRateGet(c *gin.Context) {
	var rate location.CurrencyRate
	if err := database.DB.First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "currency rate not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rate})
}

// ------------------------------------------------------------------
// NOTIFICATIONS (business-scoped, requires auth)
// ------------------------------------------------------------------

// VendorNotificationList returns notifications for the authenticated business.
func VendorNotificationList(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	q := database.DB.Model(&notifications.Notification{}).
		Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID)

	category := strings.TrimSpace(c.Query("category"))
	if category != "" {
		q = q.Where("category = ?", notifications.NotificationCategory(category))
	}
	channel := strings.TrimSpace(c.Query("channel"))
	if channel != "" {
		q = q.Where("channel = ?", notifications.NotificationChannel(channel))
	}
	if raw := strings.TrimSpace(c.Query("is_read")); raw != "" {
		q = q.Where("is_read = ?", raw == "true" || raw == "1")
	}
	if raw := strings.TrimSpace(c.Query("is_sent")); raw != "" {
		q = q.Where("is_sent = ?", raw == "true" || raw == "1")
	}

	q = q.Order("created_at DESC")
	utils.RespondPaginated[notifications.Notification](c, q, "category", "channel", "created_at")
}

// VendorNotificationGet returns a single notification for the authenticated business.
func VendorNotificationGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var n notifications.Notification
	if err := database.DB.
		Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID).
		First(&n, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": n})
}

// ------------------------------------------------------------------
// NOTIFICATION PREFERENCES (business-scoped, requires auth)
// ------------------------------------------------------------------

// VendorNotificationPreferenceGet returns the notification preferences
// for the authenticated business.
func VendorNotificationPreferenceGet(c *gin.Context) {
	businessID := middleware.GetBusinessID(c)

	var pref notifications.NotificationPreference
	if err := database.DB.
		Where("recipient_type = ? AND recipient_id = ?", notifications.RecipientBusiness, businessID).
		First(&pref).Error; err != nil {
		// Return defaults if no preference row exists yet
		pref = notifications.NotificationPreference{
			RecipientType:     notifications.RecipientBusiness,
			RecipientID:       businessID,
			AllowPush:         true,
			AllowSMS:          true,
			AllowEmail:        true,
			AllowOrderUpdates: true,
			AllowPromos:       true,
			AllowSystemAlerts: true,
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": pref})
}
