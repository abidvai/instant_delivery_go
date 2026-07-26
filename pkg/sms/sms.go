package sms

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

type alphaSMSResponse struct {
	Error int    `json:"error"`
	Msg   string `json:"msg"`
}

// Send sends an SMS via AlphaSMS (api.sms.net.bd).
// Requires ALPHASMS_API_KEY env var. Always prints to stdout in dev/testing.
func Send(to, message string) error {
	fmt.Printf("\n======================================================\n")
	fmt.Printf("[SMS / DEV TESTING] To: %s\n%s\n", to, message)
	fmt.Printf("======================================================\n\n")

	apiKey := os.Getenv("ALPHASMS_API_KEY")
	if apiKey == "" {
		return nil
	}

	// AlphaSMS expects 8801XXXXXXXXX (no leading +)
	number := strings.TrimPrefix(to, "+")

	resp, err := http.PostForm("https://api.sms.net.bd/sendsms", url.Values{
		"api_key": {apiKey},
		"msg":     {message},
		"to":      {number},
	})
	if err != nil {
		return fmt.Errorf("alphasms: request failed: %w", err)
	}
	defer resp.Body.Close()

	var result alphaSMSResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("alphasms: failed to decode response: %w", err)
	}
	if result.Error != 0 {
		return fmt.Errorf("alphasms: error %d — %s", result.Error, result.Msg)
	}
	return nil
}
