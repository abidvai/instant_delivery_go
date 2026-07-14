package osrm

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const baseURL = "https://router.project-osrm.org"

// RouteResult holds road distance, duration, and the full path geometry.
type RouteResult struct {
	DistanceMeters float64
	DurationSecs   float64
	// Coordinates is a slice of [lng, lat] points — GeoJSON order.
	Coordinates [][]float64
}

// GetRoute calls the public OSRM API and returns distance, duration, and polyline.
// Coordinates are [lng, lat] pairs as returned by GeoJSON.
func GetRoute(fromLat, fromLng, toLat, toLng float64) (*RouteResult, error) {
	url := fmt.Sprintf(
		"%s/route/v1/driving/%f,%f;%f,%f?overview=full&geometries=geojson",
		baseURL, fromLng, fromLat, toLng, toLat,
	)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("osrm route: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Geometry struct {
				Coordinates [][]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"routes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("osrm route: decode error: %w", err)
	}
	if result.Code != "Ok" || len(result.Routes) == 0 {
		return nil, fmt.Errorf("osrm route: no route found")
	}
	r := result.Routes[0]
	return &RouteResult{
		DistanceMeters: r.Distance,
		DurationSecs:   r.Duration,
		Coordinates:    r.Geometry.Coordinates,
	}, nil
}
