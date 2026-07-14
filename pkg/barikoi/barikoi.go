package barikoi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
)

const baseURL = "https://barikoi.xyz"

func apiKey() string {
	return os.Getenv("BARIKOI_API_KEY")
}

// Place is a search result from autocomplete.
type Place struct {
	ID        int64   `json:"id"`
	Address   string  `json:"address"`
	Area      string  `json:"area"`
	City      string  `json:"city"`
	District  string  `json:"district"`
	PostCode  int     `json:"postCode"`
	Latitude  float64 `json:"-"`
	Longitude float64 `json:"-"`
	LatStr    string  `json:"latitude"`
	LngStr    string  `json:"longitude"`
}

// RouteResult holds road distance and duration from the routing API.
type RouteResult struct {
	DistanceMeters float64
	DurationSecs   float64
}

// GeoDetails holds the full result of a reverse geocode lookup.
type GeoDetails struct {
	Address string
	Area    string
	City    string
}

// ReverseGeocodeDetails converts lat/lng to address, area, and city.
func ReverseGeocodeDetails(lat, lng float64) (*GeoDetails, error) {
	endpoint := fmt.Sprintf("%s/v2/api/search/reverse/geocode?longitude=%f&latitude=%f&api_key=%s",
		baseURL, lng, lat, apiKey())

	resp, err := http.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("barikoi reverse geocode: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Place struct {
			Address string `json:"address"`
			Area    string `json:"area"`
			City    string `json:"city"`
		} `json:"place"`
		Status int `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("barikoi reverse geocode: decode error: %w", err)
	}
	if result.Status != 200 || result.Place.Address == "" {
		return nil, fmt.Errorf("barikoi reverse geocode: no result")
	}
	return &GeoDetails{
		Address: result.Place.Address,
		Area:    result.Place.Area,
		City:    result.Place.City,
	}, nil
}

// ReverseGeocode converts lat/lng to a human-readable address string.
func ReverseGeocode(lat, lng float64) (string, error) {
	d, err := ReverseGeocodeDetails(lat, lng)
	if err != nil {
		return "", err
	}
	return d.Address, nil
}

// Autocomplete returns place suggestions for a search query.
func Autocomplete(query string) ([]Place, error) {
	endpoint := fmt.Sprintf("%s/v2/api/search/autocomplete/place?q=%s&api_key=%s",
		baseURL, url.QueryEscape(query), apiKey())

	resp, err := http.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("barikoi autocomplete: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Places []Place `json:"places"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("barikoi autocomplete: decode error: %w", err)
	}
	return result.Places, nil
}

// RouteDistance returns the actual road distance and duration between two points.
func RouteDistance(fromLat, fromLng, toLat, toLng float64) (*RouteResult, error) {
	endpoint := fmt.Sprintf("%s/v2/api/route/%f,%f;%f,%f?api_key=%s",
		baseURL, fromLng, fromLat, toLng, toLat, apiKey())

	resp, err := http.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("barikoi route: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
		} `json:"routes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("barikoi route: decode error: %w", err)
	}
	if result.Code != "Ok" || len(result.Routes) == 0 {
		return nil, fmt.Errorf("barikoi route: no route found")
	}
	return &RouteResult{
		DistanceMeters: result.Routes[0].Distance,
		DurationSecs:   result.Routes[0].Duration,
	}, nil
}
