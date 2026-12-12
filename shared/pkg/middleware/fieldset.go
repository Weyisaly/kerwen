package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	ctxFieldsKey       = "sparse_fields"
	ctxDataSaverKey    = "data_saver"
	ctxNetworkClassKey = "network_class"

	// Header names clients send when in Data Saver / 2G mode.
	HeaderDataSaver    = "X-Data-Saver"
	HeaderNetworkClass = "X-Network-Class" // "2g" | "3g" | "4g" | "wifi" | "unknown"
	HeaderFields       = "X-Fields"        // alternate to ?fields=
)

// NetworkClass is a coarse client-reported connection quality.
type NetworkClass string

const (
	Network2G      NetworkClass = "2g"
	Network3G      NetworkClass = "3g"
	Network4G      NetworkClass = "4g"
	NetworkWiFi    NetworkClass = "wifi"
	NetworkUnknown NetworkClass = "unknown"
)

// SparseFields + DataSaver middleware.
//
// Clients may request:
//
//	GET /api/user/products?fields=id,title,price
//	Header: X-Data-Saver: 1
//	Header: X-Network-Class: 2g
func SparseAndDataSaver() gin.HandlerFunc {
	return func(c *gin.Context) {
		fieldsRaw := c.Query("fields")
		if fieldsRaw == "" {
			fieldsRaw = c.GetHeader(HeaderFields)
		}
		if fieldsRaw != "" {
			c.Set(ctxFieldsKey, ParseFields(fieldsRaw))
		}

		saver := strings.EqualFold(c.GetHeader(HeaderDataSaver), "1") ||
			strings.EqualFold(c.GetHeader(HeaderDataSaver), "true")
		nc := NetworkClass(strings.ToLower(strings.TrimSpace(c.GetHeader(HeaderNetworkClass))))
		if nc == "" {
			nc = NetworkUnknown
		}
		if nc == Network2G || nc == Network3G {
			saver = true
		}
		c.Set(ctxDataSaverKey, saver)
		c.Set(ctxNetworkClassKey, nc)
		c.Next()
	}
}

// ParseFields turns "id,title,price" into a set.
func ParseFields(raw string) map[string]struct{} {
	parts := strings.Split(raw, ",")
	out := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out[p] = struct{}{}
		}
	}
	return out
}

// FieldsFromContext returns the requested sparse fieldset (nil = full payload).
func FieldsFromContext(c *gin.Context) map[string]struct{} {
	v, ok := c.Get(ctxFieldsKey)
	if !ok {
		return nil
	}
	fields, _ := v.(map[string]struct{})
	return fields
}

// DataSaverEnabled reports whether the client asked for reduced payloads/media.
func DataSaverEnabled(c *gin.Context) bool {
	v, _ := c.Get(ctxDataSaverKey)
	b, _ := v.(bool)
	return b
}

// NetworkClassFromContext returns the client-reported network class.
func NetworkClassFromContext(c *gin.Context) NetworkClass {
	v, ok := c.Get(ctxNetworkClassKey)
	if !ok {
		return NetworkUnknown
	}
	nc, _ := v.(NetworkClass)
	if nc == "" {
		return NetworkUnknown
	}
	return nc
}

// ProjectMap keeps only keys listed in fields. If fields is empty/nil, returns src.
func ProjectMap(src map[string]any, fields map[string]struct{}) map[string]any {
	if len(fields) == 0 || src == nil {
		return src
	}
	out := make(map[string]any, len(fields))
	for k, v := range src {
		if _, ok := fields[k]; ok {
			out[k] = v
		}
	}
	return out
}

// ProjectMaps applies ProjectMap to each element.
func ProjectMaps(rows []map[string]any, fields map[string]struct{}) []map[string]any {
	if len(fields) == 0 {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = ProjectMap(row, fields)
	}
	return out
}
