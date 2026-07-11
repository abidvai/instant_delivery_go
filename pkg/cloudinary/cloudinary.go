package cloudinary

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"
)

type uploadResponse struct {
	SecureURL string `json:"secure_url"`
	PublicID  string `json:"public_id"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Upload uploads a file to Cloudinary and returns the secure URL.
// folder is optional (e.g. "profiles", "documents").
func Upload(file io.Reader, filename, folder string) (string, error) {
	cloudName := os.Getenv("CLOUDINARY_CLOUD_NAME")
	apiKey := os.Getenv("CLOUDINARY_API_KEY")
	apiSecret := os.Getenv("CLOUDINARY_API_SECRET")

	if cloudName == "" || apiKey == "" || apiSecret == "" {
		return "", fmt.Errorf("cloudinary credentials not configured")
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)

	// Build signature string
	sigStr := "timestamp=" + ts
	if folder != "" {
		sigStr = "folder=" + folder + "&" + sigStr
	}
	sigStr += apiSecret

	h := sha1.New()
	h.Write([]byte(sigStr))
	signature := fmt.Sprintf("%x", h.Sum(nil))

	// Build multipart body
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("cloudinary: failed to create form file: %w", err)
	}
	if _, err := io.Copy(fw, file); err != nil {
		return "", fmt.Errorf("cloudinary: failed to copy file: %w", err)
	}
	w.WriteField("api_key", apiKey)
	w.WriteField("timestamp", ts)
	w.WriteField("signature", signature)
	if folder != "" {
		w.WriteField("folder", folder)
	}
	w.Close()

	apiURL := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/upload", cloudName)
	req, err := http.NewRequest("POST", apiURL, &buf)
	if err != nil {
		return "", fmt.Errorf("cloudinary: failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("cloudinary: upload request failed: %w", err)
	}
	defer resp.Body.Close()

	var result uploadResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("cloudinary: failed to decode response: %w", err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("cloudinary: %s", result.Error.Message)
	}

	return result.SecureURL, nil
}
