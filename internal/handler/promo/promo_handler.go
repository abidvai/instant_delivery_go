package promo

import (
	"net/http"

	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type PromoHandler struct {
	promoService *service.PromoService
}

func NewPromoHandler(promoService *service.PromoService) *PromoHandler {
	return &PromoHandler{promoService: promoService}
}

// GetActivePromos returns a list of currently active promo codes.
// GET /api/promos/active
func (h *PromoHandler) GetActivePromos(c *gin.Context) {
	promos, err := h.promoService.GetActivePromos()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch active promos", err.Error())
		return
	}
	response.Success(c, http.StatusOK, "Active promos fetched successfully", promos)
}
