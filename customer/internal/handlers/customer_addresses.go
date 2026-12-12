package handlers

import (
	"caravan/shared/pkg/database"
	"caravan/shared/pkg/middleware"
	"caravan/shared/pkg/models/location"
	"caravan/shared/pkg/models/users"
	"caravan/shared/pkg/utils"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ==================== ADDRESSES ====================

// ListAddresses returns all saved addresses for the customer.
func ListAddresses(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var addresses []users.UserAddress
	if err := database.DB.Where("customer_id = ? AND is_active = ?", customerID, true).
		Preload("Country").
		Preload("State").
		Preload("City").
		Preload("District").
		Preload("Street").
		Preload("Village").
		Order("is_default DESC, created_at DESC").
		Find(&addresses).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	items := make([]AddressResponse, 0, len(addresses))
	for _, a := range addresses {
		items = append(items, enrichAddress(a))
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// GetAddress returns a specific address.
func GetAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id"})
		return
	}

	var address users.UserAddress
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).
		Preload("Country").
		Preload("State").
		Preload("City").
		Preload("District").
		Preload("Street").
		Preload("Village").
		First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": enrichAddress(address)})
}

// CreateAddress creates a new saved address.
func CreateAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var req CreateAddressRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate required fields
	if strings.TrimSpace(req.Title) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required"})
		return
	}
	if strings.TrimSpace(req.AddressLine) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "address_line is required"})
		return
	}
	if req.Latitude == 0 && req.Longitude == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "latitude and longitude are required"})
		return
	}

	// Validate location hierarchy if provided
	if req.CityID != nil {
		var city location.City
		if err := database.DB.First(&city, *req.CityID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid city_id"})
			return
		}
	}
	if req.DistrictID != nil {
		var district location.District
		if err := database.DB.First(&district, *req.DistrictID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid district_id"})
			return
		}
	}
	if req.StreetID != nil {
		var street location.Street
		if err := database.DB.First(&street, *req.StreetID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid street_id"})
			return
		}
	}

	// If this is set as default, unset other defaults
	if req.IsDefault {
		database.DB.Model(&users.UserAddress{}).
			Where("customer_id = ? AND is_default = ?", customerID, true).
			Update("is_default", false)
	}

	address := users.UserAddress{
		CustomerID:     customerID,
		Title:          strings.TrimSpace(req.Title),
		AddressType:    users.AddressType(req.AddressType),
		RecipientName:  strings.TrimSpace(req.RecipientName),
		RecipientPhone: strings.TrimSpace(req.RecipientPhone),
		CountryID:      req.CountryID,
		StateID:        req.StateID,
		CityID:         req.CityID,
		DistrictID:     req.DistrictID,
		StreetID:       req.StreetID,
		VillageID:      req.VillageID,
		AddressLine:    strings.TrimSpace(req.AddressLine),
		Building:       strings.TrimSpace(req.Building),
		Apartment:      strings.TrimSpace(req.Apartment),
		Floor:          strings.TrimSpace(req.Floor),
		Entrance:       strings.TrimSpace(req.Entrance),
		DoorPhone:      strings.TrimSpace(req.DoorPhone),
		Latitude:       req.Latitude,
		Longitude:      req.Longitude,
		IsDefault:      req.IsDefault,
		IsActive:       true,
	}

	if err := database.DB.Create(&address).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Reload with relations
	database.DB.Preload("Country").Preload("State").Preload("City").
		Preload("District").Preload("Street").Preload("Village").
		First(&address, address.ID)

	c.JSON(http.StatusCreated, gin.H{"data": enrichAddress(address)})
}

// UpdateAddress updates an existing address.
func UpdateAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id"})
		return
	}

	var address users.UserAddress
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	var req UpdateAddressRequest
	if err := utils.BindAny(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// If setting as default, unset other defaults
	if req.IsDefault != nil && *req.IsDefault {
		database.DB.Model(&users.UserAddress{}).
			Where("customer_id = ? AND is_default = ? AND id != ?", customerID, true, id).
			Update("is_default", false)
	}

	updates := map[string]any{}
	if req.Title != nil {
		updates["title"] = strings.TrimSpace(*req.Title)
	}
	if req.AddressType != nil {
		updates["address_type"] = *req.AddressType
	}
	if req.RecipientName != nil {
		updates["recipient_name"] = strings.TrimSpace(*req.RecipientName)
	}
	if req.RecipientPhone != nil {
		updates["recipient_phone"] = strings.TrimSpace(*req.RecipientPhone)
	}
	if req.CountryID != nil {
		updates["country_id"] = *req.CountryID
	}
	if req.StateID != nil {
		updates["state_id"] = *req.StateID
	}
	if req.CityID != nil {
		updates["city_id"] = *req.CityID
	}
	if req.DistrictID != nil {
		updates["district_id"] = *req.DistrictID
	}
	if req.StreetID != nil {
		updates["street_id"] = *req.StreetID
	}
	if req.VillageID != nil {
		updates["village_id"] = *req.VillageID
	}
	if req.AddressLine != nil {
		updates["address_line"] = strings.TrimSpace(*req.AddressLine)
	}
	if req.Building != nil {
		updates["building"] = strings.TrimSpace(*req.Building)
	}
	if req.Apartment != nil {
		updates["apartment"] = strings.TrimSpace(*req.Apartment)
	}
	if req.Floor != nil {
		updates["floor"] = strings.TrimSpace(*req.Floor)
	}
	if req.Entrance != nil {
		updates["entrance"] = strings.TrimSpace(*req.Entrance)
	}
	if req.DoorPhone != nil {
		updates["door_phone"] = strings.TrimSpace(*req.DoorPhone)
	}
	if req.Latitude != nil {
		updates["latitude"] = *req.Latitude
	}
	if req.Longitude != nil {
		updates["longitude"] = *req.Longitude
	}
	if req.IsDefault != nil {
		updates["is_default"] = *req.IsDefault
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&address).Updates(updates).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
		if err := database.DB.Preload("Country").Preload("State").Preload("City").
			Preload("District").Preload("Street").Preload("Village").
			First(&address, address.ID).Error; err != nil {
			utils.InternalError(c, err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": enrichAddress(address)})
}

// DeleteAddress deletes (soft) an address.
func DeleteAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id"})
		return
	}

	var address users.UserAddress
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Soft delete
	if err := database.DB.Delete(&address).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "address deleted"})
}

// SetDefaultAddress sets an address as the default.
func SetDefaultAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	idStr := strings.TrimSpace(c.Param("id"))
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid address id"})
		return
	}

	// Verify address exists and belongs to customer
	var address users.UserAddress
	if err := database.DB.Where("id = ? AND customer_id = ?", id, customerID).First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "address not found"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	// Unset other defaults
	if err := database.DB.Model(&users.UserAddress{}).
		Where("customer_id = ? AND is_default = ? AND id != ?", customerID, true, id).
		Update("is_default", false).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	// Set this as default
	if err := database.DB.Model(&address).Update("is_default", true).Error; err != nil {
		utils.InternalError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "default address updated"})
}

// GetDefaultAddress returns the default address.
func GetDefaultAddress(c *gin.Context) {
	customerID := middleware.GetUserID(c)

	var address users.UserAddress
	if err := database.DB.Where("customer_id = ? AND is_default = ? AND is_active = ?", customerID, true, true).
		Preload("Country").Preload("State").Preload("City").
		Preload("District").Preload("Street").Preload("Village").
		First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "no default address set"})
		} else {
			utils.InternalError(c, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": enrichAddress(address)})
}

// AddressResponse represents an address in API responses.
type AddressResponse struct {
	ID             uint   `json:"id"`
	Code           string `json:"code"`
	Title          string `json:"title"`
	AddressType    string `json:"address_type"`
	RecipientName  string `json:"recipient_name,omitempty"`
	RecipientPhone string `json:"recipient_phone,omitempty"`

	CountryID  *uint              `json:"country_id,omitempty"`
	Country    *location.Country  `json:"country,omitempty"`
	StateID    *uint              `json:"state_id,omitempty"`
	State      *location.State    `json:"state,omitempty"`
	CityID     *uint              `json:"city_id,omitempty"`
	City       *location.City     `json:"city,omitempty"`
	DistrictID *uint              `json:"district_id,omitempty"`
	District   *location.District `json:"district,omitempty"`
	StreetID   *uint              `json:"street_id,omitempty"`
	Street     *location.Street   `json:"street,omitempty"`
	VillageID  *uint              `json:"village_id,omitempty"`
	Village    *location.Village  `json:"village,omitempty"`

	AddressLine string `json:"address_line"`
	Building    string `json:"building,omitempty"`
	Apartment   string `json:"apartment,omitempty"`
	Floor       string `json:"floor,omitempty"`
	Entrance    string `json:"entrance,omitempty"`
	DoorPhone   string `json:"door_phone,omitempty"`

	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`

	IsDefault bool `json:"is_default"`
	IsActive  bool `json:"is_active"`

	// Formatted full address for display
	FormattedAddress string `json:"formatted_address"`
}

// CreateAddressRequest represents the request to create an address.
type CreateAddressRequest struct {
	Title          string  `json:"title" form:"title" binding:"required"`
	AddressType    string  `json:"address_type" form:"address_type"`
	RecipientName  string  `json:"recipient_name" form:"recipient_name"`
	RecipientPhone string  `json:"recipient_phone" form:"recipient_phone"`
	CountryID      *uint   `json:"country_id" form:"country_id"`
	StateID        *uint   `json:"state_id" form:"state_id"`
	CityID         *uint   `json:"city_id" form:"city_id"`
	DistrictID     *uint   `json:"district_id" form:"district_id"`
	StreetID       *uint   `json:"street_id" form:"street_id"`
	VillageID      *uint   `json:"village_id" form:"village_id"`
	AddressLine    string  `json:"address_line" form:"address_line" binding:"required"`
	Building       string  `json:"building" form:"building"`
	Apartment      string  `json:"apartment" form:"apartment"`
	Floor          string  `json:"floor" form:"floor"`
	Entrance       string  `json:"entrance" form:"entrance"`
	DoorPhone      string  `json:"door_phone" form:"door_phone"`
	Latitude       float64 `json:"latitude" form:"latitude" binding:"required"`
	Longitude      float64 `json:"longitude" form:"longitude" binding:"required"`
	IsDefault      bool    `json:"is_default" form:"is_default"`
}

// UpdateAddressRequest represents the request to update an address.
type UpdateAddressRequest struct {
	Title          *string  `json:"title" form:"title"`
	AddressType    *string  `json:"address_type" form:"address_type"`
	RecipientName  *string  `json:"recipient_name" form:"recipient_name"`
	RecipientPhone *string  `json:"recipient_phone" form:"recipient_phone"`
	CountryID      *uint    `json:"country_id" form:"country_id"`
	StateID        *uint    `json:"state_id" form:"state_id"`
	CityID         *uint    `json:"city_id" form:"city_id"`
	DistrictID     *uint    `json:"district_id" form:"district_id"`
	StreetID       *uint    `json:"street_id" form:"street_id"`
	VillageID      *uint    `json:"village_id" form:"village_id"`
	AddressLine    *string  `json:"address_line" form:"address_line"`
	Building       *string  `json:"building" form:"building"`
	Apartment      *string  `json:"apartment" form:"apartment"`
	Floor          *string  `json:"floor" form:"floor"`
	Entrance       *string  `json:"entrance" form:"entrance"`
	DoorPhone      *string  `json:"door_phone" form:"door_phone"`
	Latitude       *float64 `json:"latitude" form:"latitude"`
	Longitude      *float64 `json:"longitude" form:"longitude"`
	IsDefault      *bool    `json:"is_default" form:"is_default"`
	IsActive       *bool    `json:"is_active" form:"is_active"`
}

// enrichAddress adds computed fields to address response.
func enrichAddress(a users.UserAddress) AddressResponse {
	formatted := buildFormattedAddress(a)

	return AddressResponse{
		ID:               a.ID,
		Code:             a.Code,
		Title:            a.Title,
		AddressType:      string(a.AddressType),
		RecipientName:    a.RecipientName,
		RecipientPhone:   a.RecipientPhone,
		CountryID:        a.CountryID,
		Country:          a.Country,
		StateID:          a.StateID,
		State:            a.State,
		CityID:           a.CityID,
		City:             a.City,
		DistrictID:       a.DistrictID,
		District:         a.District,
		StreetID:         a.StreetID,
		Street:           a.Street,
		VillageID:        a.VillageID,
		Village:          a.Village,
		AddressLine:      a.AddressLine,
		Building:         a.Building,
		Apartment:        a.Apartment,
		Floor:            a.Floor,
		Entrance:         a.Entrance,
		DoorPhone:        a.DoorPhone,
		Latitude:         a.Latitude,
		Longitude:        a.Longitude,
		IsDefault:        a.IsDefault,
		IsActive:         a.IsActive,
		FormattedAddress: formatted,
	}
}
