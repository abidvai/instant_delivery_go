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
// Requires ALPHASMS_API_KEY env var. Falls back to stdout in dev.
func Send(to, message string) error {
	apiKey := os.Getenv("ALPHASMS_API_KEY")
	if apiKey == "" {
		fmt.Printf("[SMS DEV] To: %s | Message: %s\n", to, message)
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
