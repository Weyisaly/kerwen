package cache

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	ns = "caravan:v1"

	TTLProduct      = time.Hour
	TTLFeed         = 30 * time.Minute
	TTLCatalog      = 24 * time.Hour
	TTLSellerPage   = 2 * time.Minute
	TTLCustomerPage = 2 * time.Minute
	TTLDashboard    = 10 * time.Minute
	TTLSample       = 30 * time.Minute

	FeedPoolSize = 4000
)

func ProductKey(id uint) string {
	return fmt.Sprintf("%s:product:%d", ns, id)
}

func CatalogEpochKey() string {
	return ns + ":catalog:epoch"
}

func CatalogSampleKey(qhash string, epoch int64) string {
	return fmt.Sprintf("%s:catalog:sample:%s:%d", ns, qhash, epoch)
}

func FeedKey(session, qhash string, epoch int64) string {
	return fmt.Sprintf("%s:feed:%s:%s:%d", ns, session, qhash, epoch)
}

func CustomerProductsKey(epoch int64, qhash string, page, limit int, sort string) string {
	return fmt.Sprintf("%s:customer:products:%d:%s:p%d:l%d:%s", ns, epoch, qhash, page, limit, sort)
}

func CategoriesKey(filter string) string {
	if filter == "" {
		filter = "_"
	}
	return ns + ":catalog:categories:" + filter
}

func ProductTypesKey() string {
	return ns + ":catalog:types"
}

func BusinessCategoriesKey() string {
	return ns + ":catalog:bizcats"
}

// BusinessCategoriesFilterKey returns a cache key that includes the is_service filter variant.
// Use when the request carries an explicit is_service query param so cached results don't collide.
func BusinessCategoriesFilterKey(isService string) string {
	return fmt.Sprintf("%s:catalog:bizcats:is_service:%s", ns, isService)
}

func SellerProductsKey(sellerID uint, qhash string, page, limit int) string {
	return fmt.Sprintf("%s:seller:%d:products:%s:p%d:l%d", ns, sellerID, qhash, page, limit)
}

func SellerProductsPattern(sellerID uint) string {
	return fmt.Sprintf("%s:seller:%d:products:*", ns, sellerID)
}

func AdminDashboardKey() string {
	return ns + ":admin:dashboard"
}

func QueryHash(pairs map[string]string) string {
	if len(pairs) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(pairs))
	for k, v := range pairs {
		if strings.TrimSpace(v) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(pairs[k])
		b.WriteByte('&')
	}
	sum := sha1.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

func UintString(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

func SeedFromString(s string) int64 {
	sum := sha1.Sum([]byte(s))
	n := int64(sum[0])<<56 | int64(sum[1])<<48 | int64(sum[2])<<40 | int64(sum[3])<<32 |
		int64(sum[4])<<24 | int64(sum[5])<<16 | int64(sum[6])<<8 | int64(sum[7])
	if n < 0 {
		return -n
	}
	return n
}
