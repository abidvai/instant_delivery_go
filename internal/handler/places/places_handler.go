package places

import (
	"net/http"
	"strconv"

	"instant_delivery_go/pkg/barikoi"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Search handles place autocomplete.
// GET /api/places/search?q=gulshan
func Search(c *gin.Context) {
	q := c.Query("q")
	if q == "" {
		response.Error(c, http.StatusBadRequest, "query param 'q' is required", nil)
		return
	}

	places, err := barikoi.Autocomplete(q)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Place search failed", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Places fetched", places)
}

// Reverse handles reverse geocoding (lat/lng → address).
// GET /api/places/reverse?lat=23.79&lng=90.40
func Reverse(c *gin.Context) {
	latStr := c.Query("lat")
	lngStr := c.Query("lng")

	lat, err := strconv.ParseFloat(latStr, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid 'lat' param", nil)
		return
	}
	lng, err := strconv.ParseFloat(lngStr, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid 'lng' param", nil)
		return
	}

	address, err := barikoi.ReverseGeocode(lat, lng)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Reverse geocode failed", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Address fetched", gin.H{"address": address})
}
