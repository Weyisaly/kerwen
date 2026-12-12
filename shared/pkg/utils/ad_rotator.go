package utils

import (
	"caravan/shared/pkg/models/ads"
	"strings"
	"sync/atomic"
)

var adRotationCounter uint64

// RotateAndFilterAds processes a list of advertisements according to format rules:
//   - FormatSlider ("SLIDER"): returns the full list of slider ads for carousel displays.
//   - All other formats (BANNER, NATIVE, INTERSTITIAL, POPUP, REWARDED, STORY, etc.):
//     instead of returning a full list, it selects exactly 1 single ad and alternates/rotates
//     on each request so that all active ads get their turn.
//   - If requestedFormat is empty, it returns all slider ads plus exactly 1 rotated ad
//     for each non-slider format present in the list.
func RotateAndFilterAds(adList []ads.Advertisement, requestedFormat string) []ads.Advertisement {
	if len(adList) == 0 {
		return []ads.Advertisement{}
	}

	reqFormatUpper := strings.ToUpper(strings.TrimSpace(requestedFormat))

	// 1. Explicit SLIDER format requested -> return all slider ads
	if reqFormatUpper == string(ads.FormatSlider) {
		return adList
	}

	// 2. Explicit non-slider format requested -> pick exactly 1 rotated ad
	if reqFormatUpper != "" {
		if len(adList) == 1 {
			return adList
		}
		idx := atomic.AddUint64(&adRotationCounter, 1) % uint64(len(adList))
		return []ads.Advertisement{adList[idx]}
	}

	// 3. No specific format requested -> keep all SLIDER ads, pick 1 rotated ad per non-slider format
	sliders := make([]ads.Advertisement, 0)
	nonSlidersByFormat := make(map[ads.AdFormat][]ads.Advertisement)

	for _, ad := range adList {
		if strings.ToUpper(string(ad.Format)) == string(ads.FormatSlider) {
			sliders = append(sliders, ad)
		} else {
			nonSlidersByFormat[ad.Format] = append(nonSlidersByFormat[ad.Format], ad)
		}
	}

	result := make([]ads.Advertisement, 0, len(sliders)+len(nonSlidersByFormat))
	result = append(result, sliders...)

	for _, formatAds := range nonSlidersByFormat {
		if len(formatAds) == 0 {
			continue
		}
		if len(formatAds) == 1 {
			result = append(result, formatAds[0])
		} else {
			idx := atomic.AddUint64(&adRotationCounter, 1) % uint64(len(formatAds))
			result = append(result, formatAds[idx])
		}
	}

	return result
}
