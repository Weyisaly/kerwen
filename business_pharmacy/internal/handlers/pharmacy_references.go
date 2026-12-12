package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------
// Pharmacy Reference Data (Locations, Currencies)
// ---------------------------------------------------------------

// PharmacyCountryList returns all countries.
func PharmacyCountryList(c *gin.Context) {
	q := database.DB.Model(&location.Country{}).Where("is_active = ?", true).Order("name ASC")
	utils.RespondPaginated[location.Country](c, q, "name", "code", "created_at")
}

// PharmacyCountryGet returns a single country.
func PharmacyCountryGet(c *gin.Context) {
	var country location.Country
	if err := database.DB.First(&country, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "country not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": country})
}

// PharmacyStateList returns states, optionally filtered by country.
func PharmacyStateList(c *gin.Context) {
	q := database.DB.Model(&location.State{}).Where("is_active = ?", true)
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.State](c, q, "name", "country_id", "created_at")
}

// PharmacyStateGet returns a single state.
func PharmacyStateGet(c *gin.Context) {
	var state location.State
	if err := database.DB.First(&state, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "state not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": state})
}

// PharmacyCityList returns cities, optionally filtered by state/country.
func PharmacyCityList(c *gin.Context) {
	q := database.DB.Model(&location.City{}).Where("is_active = ?", true)
	if stateID := c.Query("state_id"); stateID != "" {
		q = q.Where("state_id = ?", stateID)
	}
	if countryID := c.Query("country_id"); countryID != "" {
		q = q.Where("country_id = ?", countryID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.City](c, q, "name", "state_id", "created_at")
}

// PharmacyCityGet returns a single city.
func PharmacyCityGet(c *gin.Context) {
	var city location.City
	if err := database.DB.First(&city, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "city not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": city})
}

// PharmacyDistrictList returns districts, optionally filtered by city.
func PharmacyDistrictList(c *gin.Context) {
	q := database.DB.Model(&location.District{}).Where("is_active = ?", true)
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.District](c, q, "name", "city_id", "created_at")
}

// PharmacyDistrictGet returns a single district.
func PharmacyDistrictGet(c *gin.Context) {
	var district location.District
	if err := database.DB.First(&district, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "district not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": district})
}

// PharmacyVillageList returns villages, optionally filtered by district.
func PharmacyVillageList(c *gin.Context) {
	q := database.DB.Model(&location.Village{}).Where("is_active = ?", true)
	if districtID := c.Query("district_id"); districtID != "" {
		q = q.Where("district_id = ?", districtID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Village](c, q, "name", "district_id", "created_at")
}

// PharmacyVillageGet returns a single village.
func PharmacyVillageGet(c *gin.Context) {
	var village location.Village
	if err := database.DB.First(&village, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "village not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": village})
}

// PharmacyStreetList returns streets, optionally filtered by city/district.
func PharmacyStreetList(c *gin.Context) {
	q := database.DB.Model(&location.Street{}).Where("is_active = ?", true)
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	if districtID := c.Query("district_id"); districtID != "" {
		q = q.Where("district_id = ?", districtID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Street](c, q, "name", "city_id", "created_at")
}

// PharmacyStreetGet returns a single street.
func PharmacyStreetGet(c *gin.Context) {
	var street location.Street
	if err := database.DB.First(&street, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "street not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": street})
}

// PharmacyLocationList returns locations (addresses), optionally filtered.
func PharmacyLocationList(c *gin.Context) {
	q := database.DB.Model(&location.Location{}).Where("is_active = ?", true)
	if cityID := c.Query("city_id"); cityID != "" {
		q = q.Where("city_id = ?", cityID)
	}
	if districtID := c.Query("district_id"); districtID != "" {
		q = q.Where("district_id = ?", districtID)
	}
	q = q.Order("name ASC")
	utils.RespondPaginated[location.Location](c, q, "name", "city_id", "created_at")
}

// PharmacyLocationGet returns a single location.
func PharmacyLocationGet(c *gin.Context) {
	var loc location.Location
	if err := database.DB.First(&loc, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "location not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": loc})
}

// PharmacyCurrencyList returns all currencies.
func PharmacyCurrencyList(c *gin.Context) {
	q := database.DB.Model(&location.Currency{}).Where("is_active = ?", true).Order("code ASC")
	utils.RespondPaginated[location.Currency](c, q, "code", "name", "created_at")
}

// PharmacyCurrencyGet returns a single currency.
func PharmacyCurrencyGet(c *gin.Context) {
	var currency location.Currency
	if err := database.DB.First(&currency, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "currency not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": currency})
}

// PharmacyCurrencyRateList returns currency rates, optionally filtered.
func PharmacyCurrencyRateList(c *gin.Context) {
	q := database.DB.Model(&location.CurrencyRate{})
	if base := c.Query("base_currency"); base != "" {
		q = q.Where("base_currency = ?", base)
	}
	if quote := c.Query("quote_currency"); quote != "" {
		q = q.Where("quote_currency = ?", quote)
	}
	q = q.Order("created_at DESC")
	utils.RespondPaginated[location.CurrencyRate](c, q, "base_currency", "quote_currency", "rate", "created_at")
}

// PharmacyCurrencyRateGet returns a single currency rate.
func PharmacyCurrencyRateGet(c *gin.Context) {
	var rate location.CurrencyRate
	if err := database.DB.First(&rate, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "currency rate not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rate})
}
