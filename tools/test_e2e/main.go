package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"instant_delivery_go/pkg/jwt"
)

const (
	baseURL   = "http://localhost:8080"
	redisAddr = "localhost:6379"
)

type apiResponse struct {
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type wsEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func main() {
	rand.Seed(time.Now().UnixNano())

	checkHistoryCount := func(path string, headers map[string]string, expectedCount int, expectedOrderID string) {
		res := callAPI(http.MethodGet, path, headers, nil)
		var list []map[string]interface{}
		if err := json.Unmarshal(res.Data, &list); err != nil {
			logFatal("failed to unmarshal history list: %v", err)
		}
		if len(list) != expectedCount {
			logFatal("expected history count %d for path %s, got %d", expectedCount, path, len(list))
		}
		if expectedCount > 0 && expectedOrderID != "" {
			found := false
			for _, item := range list {
				if item["order_id"].(string) == expectedOrderID {
					found = true
					partner, ok := item["partner"].(map[string]interface{})
					if !ok || partner == nil {
						logFatal("expected partner info to be present in order history item")
					}
					if partner["id"].(string) == "" || partner["name"].(string) == "" || partner["phone"].(string) == "" {
						logFatal("partner info fields are empty in order history item: %v", partner)
					}
					break
				}
			}
			if !found {
				logFatal("expected order ID %s to be present in history, but it wasn't found", expectedOrderID)
			}
		}
	}

	fmt.Println("🚀 Starting End-to-End API and WebSocket Flow Test...")

	// Initialize Redis client to fetch OTPs
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("❌ Failed to connect to Redis on %s: %v\n", redisAddr, err)
		fmt.Println("Please make sure Redis is running locally.")
		os.Exit(1)
	}
	fmt.Println("✅ Connected to Redis successfully.")

	// Check if server is running
	resp, err := http.Get(baseURL + "/ping")
	if err != nil {
		fmt.Printf("❌ Server is not running on %s. Please start it using 'go run cmd/api/main.go'\n", baseURL)
		os.Exit(1)
	}
	resp.Body.Close()
	fmt.Println("✅ Target API server is online.")

	// 1. Sign up Customer
	custPhone := fmt.Sprintf("+88017%08d", rand.Intn(100000000))
	custPass := "password123"
	fmt.Printf("\n[Step 1] Signing up customer (Phone: %s)...\n", custPhone)
	signupCustPayload := map[string]string{
		"name":     "E2E Customer",
		"phone":    custPhone,
		"email":    fmt.Sprintf("customer_%s@example.com", custPhone[4:]),
		"password": custPass,
		"role":     "customer",
	}
	callAPI(http.MethodPost, "/api/user/auth/signup", nil, signupCustPayload)

	// 2. Fetch Customer OTP from Redis
	custOTPKey := "signup:" + custPhone
	custOTP, err := rdb.Get(ctx, custOTPKey).Result()
	if err != nil {
		logFatal("failed to get customer OTP from Redis: %v", err)
	}
	fmt.Printf("➡️ Retrieved Customer Signup OTP: %s\n", custOTP)

	// 3. Verify Customer Phone
	fmt.Println("\n[Step 2] Verifying customer phone...")
	verifyCustPayload := map[string]string{
		"phone": custPhone,
		"otp":   custOTP,
	}
	verifyCustRes := callAPI(http.MethodPost, "/api/user/auth/verify-phone", nil, verifyCustPayload)
	var custTokens map[string]interface{}
	json.Unmarshal(verifyCustRes.Data, &custTokens)
	custAccessToken := custTokens["access_token"].(string)
	custUserID := custTokens["user"].(map[string]interface{})["id"].(string)
	fmt.Printf("✅ Customer verified. User ID: %s\n", custUserID)

	// Connect Customer WebSocket
	wsBaseURL := strings.Replace(baseURL, "http", "ws", 1)
	custWsURL := fmt.Sprintf("%s/ws/connect?token=%s", wsBaseURL, custAccessToken)
	custWS, _, err := websocket.Dial(ctx, custWsURL, nil)
	if err != nil {
		logFatal("failed to connect customer WebSocket: %v", err)
	}
	defer custWS.Close(websocket.StatusNormalClosure, "test finished")
	fmt.Println("➡️ Customer WebSocket connected successfully.")

	// 4. Sign up Rider
	riderPhone := fmt.Sprintf("+88018%08d", rand.Intn(100000000))
	riderPass := "password123"
	fmt.Printf("\n[Step 3] Signing up rider (Phone: %s)...\n", riderPhone)
	signupRiderPayload := map[string]string{
		"name":     "E2E Rider",
		"phone":    riderPhone,
		"email":    fmt.Sprintf("rider_%s@example.com", riderPhone[4:]),
		"password": riderPass,
		"role":     "rider",
	}
	callAPI(http.MethodPost, "/api/user/auth/signup", nil, signupRiderPayload)

	// 5. Fetch Rider OTP from Redis
	riderOTPKey := "signup:" + riderPhone
	riderOTP, err := rdb.Get(ctx, riderOTPKey).Result()
	if err != nil {
		logFatal("failed to get rider OTP from Redis: %v", err)
	}
	fmt.Printf("➡️ Retrieved Rider Signup OTP: %s\n", riderOTP)

	// 6. Verify Rider Phone
	fmt.Println("\n[Step 4] Verifying rider phone...")
	verifyRiderPayload := map[string]string{
		"phone": riderPhone,
		"otp":   riderOTP,
	}
	verifyRiderRes := callAPI(http.MethodPost, "/api/user/auth/verify-phone", nil, verifyRiderPayload)
	var riderTokens map[string]interface{}
	json.Unmarshal(verifyRiderRes.Data, &riderTokens)
	riderAccessToken := riderTokens["access_token"].(string)
	riderUserID := riderTokens["user"].(map[string]interface{})["id"].(string)
	fmt.Printf("✅ Rider verified. User ID: %s\n", riderUserID)

	// Connect Rider WebSocket
	riderWsURL := fmt.Sprintf("%s/ws/connect?token=%s", wsBaseURL, riderAccessToken)
	riderWS, _, err := websocket.Dial(ctx, riderWsURL, nil)
	if err != nil {
		logFatal("failed to connect rider WebSocket: %v", err)
	}
	defer riderWS.Close(websocket.StatusNormalClosure, "test finished")
	fmt.Println("➡️ Rider WebSocket connected successfully.")

	// 7. Apply for Rider Verification (Documents)
	fmt.Println("\n[Step 5] Rider applying for verification...")
	applyPayload := map[string]string{
		"nid_number":               "1234567890",
		"nid_file_url":             "http://example.com/nid.jpg",
		"license_number":           "DL-998877",
		"driving_license_file_url": "http://example.com/dl.jpg",
		"vehicle_info_file_url":    "http://example.com/vehicle.jpg",
		"vehicle_type":             "bike",
		"brand":                    "Honda",
		"model":                    "CG125",
		"plate_number":             fmt.Sprintf("DHAKA-METRO-LA-%d-%d", rand.Intn(100), rand.Intn(10000)),
		"fuel_type":                "petrol",
	}
	riderHeaders := map[string]string{"Authorization": "Bearer " + riderAccessToken}
	callAPI(http.MethodPost, "/api/rider/apply-verification", riderHeaders, applyPayload)

	// 8. Verify/Approve Rider as Admin
	fmt.Println("\n[Step 6] Admin approving rider verification status...")
	adminUserID := uuid.New()
	adminToken, _, err := jwt.GenerateToken(adminUserID, "admin")
	if err != nil {
		logFatal("failed to generate admin token: %v", err)
	}
	adminHeaders := map[string]string{"Authorization": "Bearer " + adminToken}
	verifyRiderReq := map[string]string{"status": "verified"}
	callAPI(http.MethodPut, fmt.Sprintf("/api/admin/riders/%s/verify", riderUserID), adminHeaders, verifyRiderReq)
	fmt.Println("✅ Rider status updated to verified.")

	// Set Rider to online
	fmt.Println("\n[Step 6b] Setting rider online...")
	onlinePayload := map[string]interface{}{
		"is_online": true,
	}
	callAPI(http.MethodPut, "/api/rider/profile", riderHeaders, onlinePayload)
	fmt.Println("✅ Rider is now online.")

	// 9. Login Customer to refresh access token if needed
	fmt.Println("\n[Step 7] Testing customer login...")
	loginCustPayload := map[string]string{
		"phone":    custPhone,
		"password": custPass,
	}
	loginCustRes := callAPI(http.MethodPost, "/api/user/auth/login", nil, loginCustPayload)
	var loginTokens map[string]interface{}
	json.Unmarshal(loginCustRes.Data, &loginTokens)
	custAccessToken = loginTokens["access_token"].(string)

	// 10. Customer Creates Order
	fmt.Println("\n[Step 8] Customer creating a delivery order...")
	orderPayload := map[string]interface{}{
		"pickup_lat":     23.8103,
		"pickup_lng":     90.4125,
		"drop_lat":       23.7561,
		"drop_lng":       90.3762,
		"parcel_type":    "Document",
		"weight":         1.5,
		"description":    "Emergency document delivery",
		"payment_method": "COD",
	}
	custHeaders := map[string]string{"Authorization": "Bearer " + custAccessToken}
	createOrderRes := callAPI(http.MethodPost, "/api/orders", custHeaders, orderPayload)
	var orderData map[string]interface{}
	json.Unmarshal(createOrderRes.Data, &orderData)
	orderID := orderData["id"].(string)
	fmt.Printf("✅ Order created successfully. Order ID: %s\n", orderID)

	// Verify that the Rider WS receives the NEW_ORDER broadcast
	fmt.Println("➡️ Verifying Rider WebSocket received the live order broadcast...")
	var newOrderMsg wsEnvelope
	if err := wsjson.Read(ctx, riderWS, &newOrderMsg); err != nil {
		logFatal("failed to read NEW_ORDER from rider WebSocket: %v", err)
	}
	if newOrderMsg.Type != "NEW_ORDER" {
		logFatal("expected WS message type 'NEW_ORDER', got '%s'", newOrderMsg.Type)
	}
	fmt.Println("✅ Rider WebSocket successfully received 'NEW_ORDER' broadcast.")

	// 11. Rider Claims Order
	fmt.Printf("\n[Step 9] Rider claiming the order %s...\n", orderID)
	callAPI(http.MethodPost, fmt.Sprintf("/api/orders/%s/claim", orderID), riderHeaders, nil)
	fmt.Println("✅ Order claimed successfully by rider.")

	// Try to toggle Rider to offline while order is CLAIMED - should fail
	fmt.Println("➡️ Verifying Rider cannot go offline while they have an active order (CLAIMED)...")
	offlinePayload := map[string]interface{}{
		"is_online": false,
	}
	{
		offlineBodyBytes, _ := json.Marshal(offlinePayload)
		offlineReq, _ := http.NewRequest(http.MethodPut, baseURL+"/api/rider/profile", bytes.NewReader(offlineBodyBytes))
		offlineReq.Header.Set("Content-Type", "application/json")
		offlineReq.Header.Set("Authorization", "Bearer "+riderAccessToken)
		httpClient := &http.Client{}
		offlineResp, err := httpClient.Do(offlineReq)
		if err != nil {
			logFatal("failed to perform offline toggle request: %v", err)
		}
		offlineResp.Body.Close()
		if offlineResp.StatusCode != http.StatusBadRequest {
			logFatal("expected offline toggle to fail with 400 Bad Request, got status %d", offlineResp.StatusCode)
		}
	}
	fmt.Println("✅ Offline toggle rejected as expected.")

	// Verify active/completed order history after CLAIMED
	fmt.Println("➡️ Verifying active/completed order history after CLAIMED...")
	checkHistoryCount("/api/orders/history?status=active", custHeaders, 1, orderID)
	checkHistoryCount("/api/orders/history?status=completed", custHeaders, 0, "")
	checkHistoryCount("/api/rider/orders/history?status=active", riderHeaders, 1, orderID)
	checkHistoryCount("/api/rider/orders/history?status=completed", riderHeaders, 0, "")
	fmt.Println("✅ Order history counts and partner info verified successfully after CLAIMED.")

	// Verify that the Customer WS receives the ORDER_CLAIMED_BY_RIDER notification
	fmt.Println("➡️ Verifying Customer WebSocket received the claim notification...")
	var claimMsg wsEnvelope
	if err := wsjson.Read(ctx, custWS, &claimMsg); err != nil {
		logFatal("failed to read ORDER_CLAIMED_BY_RIDER from customer WebSocket: %v", err)
	}
	if claimMsg.Type != "ORDER_CLAIMED_BY_RIDER" {
		logFatal("expected WS message type 'ORDER_CLAIMED_BY_RIDER', got '%s'", claimMsg.Type)
	}
	fmt.Println("✅ Customer WebSocket successfully received 'ORDER_CLAIMED_BY_RIDER' notification.")

	// 12. Rider Confirms Pickup
	fmt.Println("\n[Step 10] Rider confirming parcel pickup...")
	callAPI(http.MethodPost, fmt.Sprintf("/api/rider/orders/%s/pickup", orderID), riderHeaders, nil)
	fmt.Println("✅ Pickup confirmed. Order is now IN_TRANSIT.")

	// Try to toggle Rider to offline while order is PICKED_UP - should fail
	fmt.Println("➡️ Verifying Rider cannot go offline while they have an active order (PICKED_UP)...")
	{
		offlineBodyBytes, _ := json.Marshal(offlinePayload)
		offlineReq2, _ := http.NewRequest(http.MethodPut, baseURL+"/api/rider/profile", bytes.NewReader(offlineBodyBytes))
		offlineReq2.Header.Set("Content-Type", "application/json")
		offlineReq2.Header.Set("Authorization", "Bearer "+riderAccessToken)
		httpClient := &http.Client{}
		offlineResp2, err := httpClient.Do(offlineReq2)
		if err != nil {
			logFatal("failed to perform offline toggle request: %v", err)
		}
		offlineResp2.Body.Close()
		if offlineResp2.StatusCode != http.StatusBadRequest {
			logFatal("expected offline toggle to fail with 400 Bad Request, got status %d", offlineResp2.StatusCode)
		}
	}
	fmt.Println("✅ Offline toggle rejected as expected.")

	// Verify that the Customer WS receives the ORDER_PICKED_UP notification
	fmt.Println("➡️ Verifying Customer WebSocket received the pickup notification...")
	var pickupMsg wsEnvelope
	if err := wsjson.Read(ctx, custWS, &pickupMsg); err != nil {
		logFatal("failed to read ORDER_PICKED_UP from customer WebSocket: %v", err)
	}
	if pickupMsg.Type != "ORDER_PICKED_UP" {
		logFatal("expected WS message type 'ORDER_PICKED_UP', got '%s'", pickupMsg.Type)
	}
	fmt.Println("✅ Customer WebSocket successfully received 'ORDER_PICKED_UP' notification.")

	// 13. Rider Sends Live Location update over WebSocket
	fmt.Println("\n[Step 11] Rider sending live location update over WebSocket...")
	riderLocPayload := wsEnvelope{
		Type:    "UPDATE_LOCATION",
		Payload: json.RawMessage(fmt.Sprintf(`{"lat":23.8115,"lng":90.4130,"order_id":"%s"}`, orderID)),
	}
	if err := wsjson.Write(ctx, riderWS, riderLocPayload); err != nil {
		logFatal("failed to write location update to rider WebSocket: %v", err)
	}

	// Verify that the Customer WS receives the location update forward
	fmt.Println("➡️ Verifying Customer WebSocket received the forwarded location update...")
	var customerLocMsg wsEnvelope
	if err := wsjson.Read(ctx, custWS, &customerLocMsg); err != nil {
		logFatal("failed to read location update from customer WebSocket: %v", err)
	}
	if customerLocMsg.Type != "RIDER_LOCATION_UPDATE" {
		logFatal("expected WS message type 'RIDER_LOCATION_UPDATE', got '%s'", customerLocMsg.Type)
	}
	fmt.Printf("✅ Customer WebSocket received live rider position: %s\n", string(customerLocMsg.Payload))

	// 14. Rider Generates Delivery OTP
	fmt.Println("\n[Step 12] Rider generating delivery OTP at destination...")
	callAPI(http.MethodPost, fmt.Sprintf("/api/rider/orders/%s/generate-otp", orderID), riderHeaders, nil)

	// Verify that the Customer WS receives the DELIVERY_OTP_GENERATED notification
	fmt.Println("➡️ Verifying Customer WebSocket received the delivery OTP...")
	var otpMsg wsEnvelope
	if err := wsjson.Read(ctx, custWS, &otpMsg); err != nil {
		logFatal("failed to read DELIVERY_OTP_GENERATED from customer WebSocket: %v", err)
	}
	if otpMsg.Type != "DELIVERY_OTP_GENERATED" {
		logFatal("expected WS message type 'DELIVERY_OTP_GENERATED', got '%s'", otpMsg.Type)
	}
	fmt.Printf("✅ Customer WebSocket successfully received 'DELIVERY_OTP_GENERATED': %s\n", string(otpMsg.Payload))

	// 15. Fetch Delivery OTP from Redis
	deliveryOTPKey := "delivery:" + orderID
	deliveryOTP, err := rdb.Get(ctx, deliveryOTPKey).Result()
	if err != nil {
		logFatal("failed to get delivery OTP from Redis: %v", err)
	}
	fmt.Printf("➡️ Retrieved Delivery OTP: %s\n", deliveryOTP)

	// 16. Rider Verifies Delivery OTP
	fmt.Println("\n[Step 13] Rider verifying delivery OTP to complete order...")
	verifyOTPPayload := map[string]string{
		"otp": deliveryOTP,
	}
	callAPI(http.MethodPost, fmt.Sprintf("/api/rider/orders/%s/verify-otp", orderID), riderHeaders, verifyOTPPayload)

	// Verify that the Customer WS receives the ORDER_DELIVERED notification
	fmt.Println("➡️ Verifying Customer WebSocket received the delivery confirmation...")
	var deliveryMsg wsEnvelope
	if err := wsjson.Read(ctx, custWS, &deliveryMsg); err != nil {
		logFatal("failed to read ORDER_DELIVERED from customer WebSocket: %v", err)
	}
	if deliveryMsg.Type != "ORDER_DELIVERED" {
		logFatal("expected WS message type 'ORDER_DELIVERED', got '%s'", deliveryMsg.Type)
	}
	fmt.Println("✅ Customer WebSocket successfully received 'ORDER_DELIVERED' notification.")

	// Try to toggle Rider to offline now that the order is DELIVERED - should succeed
	fmt.Println("➡️ Verifying Rider can go offline now that the order is DELIVERED...")
	callAPI(http.MethodPut, "/api/rider/profile", riderHeaders, offlinePayload)
	fmt.Println("✅ Offline toggle succeeded as expected.")

	// Verify active/completed order history after DELIVERED
	fmt.Println("➡️ Verifying active/completed order history after DELIVERED...")
	checkHistoryCount("/api/orders/history?status=active", custHeaders, 0, "")
	checkHistoryCount("/api/orders/history?status=completed", custHeaders, 1, orderID)
	checkHistoryCount("/api/rider/orders/history?status=active", riderHeaders, 0, "")
	checkHistoryCount("/api/rider/orders/history?status=completed", riderHeaders, 1, orderID)
	fmt.Println("✅ Order history counts and partner info verified successfully after DELIVERED.")

	// 15. Customer Rating the Rider
	fmt.Println("\n[Step 14] Customer rating the rider...")
	ratePayload := map[string]interface{}{
		"rating": 5.0,
		"review": "Awesome delivery rider!",
	}
	customerHeaders := map[string]string{"Authorization": "Bearer " + custAccessToken}
	callAPI(http.MethodPost, fmt.Sprintf("/api/orders/%s/rate", orderID), customerHeaders, ratePayload)

	// Verify duplicate rating fails
	fmt.Println("➡️ Verifying duplicate rating is rejected...")
	bodyBytes, _ := json.Marshal(ratePayload)
	req, _ := http.NewRequest(http.MethodPost, baseURL+fmt.Sprintf("/api/orders/%s/rate", orderID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+custAccessToken)
	httpClient := &http.Client{}
	resp, httpErr := httpClient.Do(req)
	if httpErr != nil {
		logFatal("failed to perform duplicate rating request: %v", httpErr)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusBadRequest {
		logFatal("expected duplicate rating to fail with 409 or 400, got status %d", resp.StatusCode)
	}
	fmt.Println("✅ Duplicate rating rejected correctly.")

	fmt.Println("\n🎉🎉 All E2E Integration API and WebSocket tests passed successfully! 🎉🎉")
}

func callAPI(method, path string, headers map[string]string, body interface{}) *apiResponse {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			logFatal("failed to marshal body: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, baseURL+path, bodyReader)
	if err != nil {
		logFatal("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		logFatal("failed to perform request: %v", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		logFatal("failed to read response body: %v", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr apiResponse
		_ = json.Unmarshal(respBody, &apiErr)
		logFatal("received non-2xx status code %d for %s %s: Message='%s', Data='%s'",
			resp.StatusCode, method, path, apiErr.Message, string(respBody))
	}

	var res apiResponse
	if err := json.Unmarshal(respBody, &res); err != nil {
		logFatal("failed to unmarshal API response JSON: %v", err)
	}

	if res.Status != "success" {
		logFatal("API response indicates failure: %s", res.Message)
	}

	fmt.Printf("   [API Success] %s %s -> %s\n", method, path, res.Message)
	return &res
}

func logFatal(format string, args ...interface{}) {
	fmt.Printf("\n❌ "+format+"\n", args...)
	os.Exit(1)
}
