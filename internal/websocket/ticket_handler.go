package websocket

import (
	"instant_delivery_go/pkg/response"
	"instant_delivery_go/pkg/wsticket"
	"net/http"

	"github.com/gin-gonic/gin"
)

// IssueTicketHandler issues a short-lived, single-use ticket for the
// already-authenticated caller (behind the normal AuthMiddleware), so a
// browser client can authenticate ws/connect without putting a real JWT in
// a URL — see pkg/wsticket for why.
// GET /api/ws-ticket
func IssueTicketHandler(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	role, _ := c.Get("role")

	ticket, err := wsticket.Generate(userID.(string), role.(string))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to issue ticket", nil)
		return
	}

	response.Success(c, http.StatusOK, "Ticket issued", gin.H{
		"ticket":             ticket,
		"expires_in_seconds": 30,
	})
}
