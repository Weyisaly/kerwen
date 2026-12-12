package delivery

import (
	"bytes"
	"caravan/pkg/models/delivery"
	"caravan/pkg/models/users"
	"caravan/pkg/utils"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// DeliveryServiceClient provides a client for interacting with the delivery service
type DeliveryServiceClient struct {
	BaseURL    string
	HTTPClient *http.Client
	AuthToken  string
}

// NewDeliveryServiceClient creates a new delivery service client
func NewDeliveryServiceClient(baseURL, authToken string) *DeliveryServiceClient {
	return &DeliveryServiceClient{
		BaseURL: strings.TrimSuffix(baseURL, "/"),
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		AuthToken: authToken,
	}
}

// SetAuthToken updates the authentication token
func (c *DeliveryServiceClient) SetAuthToken(token string) {
	c.AuthToken = token
}

// doRequest performs an HTTP request
func (c *DeliveryServiceClient) doRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	if c.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.AuthToken)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("delivery service error: %s - %s", resp.Status, string(respBody))
	}

	return respBody, nil
}

// ==================== ZONES ====================

// GetZones retrieves all active delivery zones
func (c *DeliveryServiceClient) GetZones(ctx context.Context, cityID *uint) ([]delivery.DeliveryZone, error) {
	path := "/api/v1/delivery/zones"
	if cityID != nil {
		path += fmt.Sprintf("?city_id=%d", *cityID)
	}

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data []delivery.DeliveryZone `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// GetZone retrieves a single delivery zone
func (c *DeliveryServiceClient) GetZone(ctx context.Context, zoneID uint) (*delivery.DeliveryZone, error) {
	body, err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/v1/delivery/zones/%d", zoneID), nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryZone `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== RATES ====================

// GetRates retrieves delivery rates for a business
func (c *DeliveryServiceClient) GetRates(ctx context.Context, businessID uint, filters map[string]string) ([]delivery.DeliveryRate, error) {
	path := fmt.Sprintf("/api/v1/business/%d/delivery/rates", businessID)
	if len(filters) > 0 {
		params := []string{}
		for k, v := range filters {
			params = append(params, fmt.Sprintf("%s=%s", k, v))
		}
		path += "?" + strings.Join(params, "&")
	}

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data []delivery.DeliveryRate `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// CreateRate creates a new delivery rate
func (c *DeliveryServiceClient) CreateRate(ctx context.Context, businessID uint, req *delivery.DeliveryRate) (*delivery.DeliveryRate, error) {
	body, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/rates", businessID), req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryRate `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== DELIVERY CALLS ====================

// CreateDeliveryCall creates a new delivery call
func (c *DeliveryServiceClient) CreateDeliveryCall(ctx context.Context, businessID uint, req *delivery.DeliveryCall) (*delivery.DeliveryCall, error) {
	body, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/calls", businessID), req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// GetDeliveryCalls retrieves delivery calls for a business
func (c *DeliveryServiceClient) GetDeliveryCalls(ctx context.Context, businessID uint, filters map[string]string) ([]delivery.DeliveryCall, error) {
	path := fmt.Sprintf("/api/v1/business/%d/delivery/calls", businessID)
	if len(filters) > 0 {
		params := []string{}
		for k, v := range filters {
			params = append(params, fmt.Sprintf("%s=%s", k, v))
		}
		path += "?" + strings.Join(params, "&")
	}

	body, err := c.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data []delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// GetDeliveryCall retrieves a single delivery call
func (c *DeliveryServiceClient) GetDeliveryCall(ctx context.Context, businessID, callID uint) (*delivery.DeliveryCall, error) {
	body, err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/v1/business/%d/delivery/calls/%d", businessID, callID), nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// UpdateDeliveryCallStatus updates a delivery call status
func (c *DeliveryServiceClient) UpdateDeliveryCallStatus(ctx context.Context, businessID, callID uint, req map[string]interface{}) (*delivery.DeliveryCall, error) {
	body, err := c.doRequest(ctx, "PUT", fmt.Sprintf("/api/v1/business/%d/delivery/calls/%d/status", businessID, callID), req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== LOGISTICS INTEGRATION ====================

// CreateLogisticsDeliveryCall creates a delivery call using a logistics business
func (c *DeliveryServiceClient) CreateLogisticsDeliveryCall(ctx context.Context, businessID, logisticsBusinessID uint, req interface{}) (*delivery.DeliveryCall, error) {
	body, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/logistics-businesses/%d/calls", businessID, logisticsBusinessID), req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// GetLogisticsBusinessRates retrieves rates from logistics businesses
func (c *DeliveryServiceClient) GetLogisticsBusinessRates(ctx context.Context, businessID uint) ([]map[string]interface{}, error) {
	body, err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/v1/business/%d/delivery/logistics-businesses", businessID), nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== DRIVER MANAGEMENT ====================

// GetDrivers retrieves drivers for a business
func (c *DeliveryServiceClient) GetDrivers(ctx context.Context, businessID uint) ([]users.DeliveryAgent, error) {
	body, err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/v1/business/%d/drivers", businessID), nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data []users.DeliveryAgent `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// AssignDriverToCall assigns a driver to a delivery call
func (c *DeliveryServiceClient) AssignDriverToCall(ctx context.Context, businessID, callID, driverID uint) (*delivery.DeliveryCall, error) {
	body, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/calls/%d/assign", businessID, callID), map[string]uint{"driver_id": driverID})
	if err != nil {
		return nil, err
	}

	var response struct {
		Data *delivery.DeliveryCall `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== PRICE CALCULATION ====================

// CalculateDeliveryPrice calculates delivery price
func (c *DeliveryServiceClient) CalculateDeliveryPrice(ctx context.Context, req map[string]interface{}) (map[string]interface{}, error) {
	body, err := c.doRequest(ctx, "POST", "/api/v1/delivery/rates/calculate", req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ==================== WEBHOOK HANDLERS ====================

// DeliveryWebhookPayload represents a delivery webhook payload
type DeliveryWebhookPayload struct {
	EventType  string                 `json:"event_type"` // CALL_CREATED, CALL_ASSIGNED, CALL_PICKUP, CALL_DELIVERED, CALL_FAILED, CALL_CANCELLED, STATUS_CHANGED
	Timestamp  time.Time              `json:"timestamp"`
	BusinessID uint                   `json:"business_id"`
	Data       map[string]interface{} `json:"data"`
}

// RegisterWebhook registers a webhook URL for delivery events
func (c *DeliveryServiceClient) RegisterWebhook(ctx context.Context, businessID uint, webhookURL string, events []string) error {
	req := map[string]interface{}{
		"url":    webhookURL,
		"events": events,
	}
	_, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/webhooks", businessID), req)
	return err
}

// ==================== UTILITY FUNCTIONS ====================

// GetClientFromContext extracts delivery client from gin context
func GetClientFromContext(c *gin.Context) *DeliveryServiceClient {
	if client, exists := c.Get("delivery_client"); exists {
		if client, ok := client.(*DeliveryServiceClient); ok {
			return client
		}
	}
	return nil
}

// DeliveryMiddleware adds delivery client to gin context
func DeliveryMiddleware(client *DeliveryServiceClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("delivery_client", client)
		c.Next()
	}
}

// ==================== BATCH OPERATIONS ====================

// BulkCreateDeliveryCalls creates multiple delivery calls
func (c *DeliveryServiceClient) BulkCreateDeliveryCalls(ctx context.Context, businessID uint, calls []delivery.DeliveryCall) ([]delivery.DeliveryCall, error) {
	req := map[string]interface{}{
		"deliveries": calls,
	}
	body, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/bulk-create", businessID), req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data struct {
			Created int                     `json:"created"`
			Failed  int                     `json:"failed"`
			Calls   []delivery.DeliveryCall `json:"calls"`
			Errors  []string                `json:"errors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data.Calls, nil
}

// GetDeliveryTracking gets real-time tracking for a delivery
func (c *DeliveryServiceClient) GetDeliveryTracking(ctx context.Context, businessID, callID uint) (map[string]interface{}, error) {
	body, err := c.doRequest(ctx, "GET", fmt.Sprintf("/api/v1/business/%d/delivery/calls/%d/tracking", businessID, callID), nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ProofOfDeliveryUpload uploads proof of delivery
func (c *DeliveryServiceClient) ProofOfDeliveryUpload(ctx context.Context, businessID, callID uint, req map[string]interface{}) error {
	_, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/business/%d/delivery/calls/%d/proofs", businessID, callID), req)
	return err
}
