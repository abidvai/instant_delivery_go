package upload

import (
	"net/http"
	"path/filepath"
	"strings"

	"instant_delivery_go/pkg/cloudinary"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

const maxFileSize = 5 << 20 // 5 MB

// Upload handles multipart file upload → Cloudinary → returns secure URL.
// POST /api/upload?folder=profiles|documents|vehicles
func Upload(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(maxFileSize); err != nil {
		if strings.Contains(err.Error(), "too large") || strings.Contains(err.Error(), "size") {
			response.Error(c, http.StatusBadRequest, "File too large (max 5 MB)", nil)
		} else {
			response.Error(c, http.StatusBadRequest, "No file provided — use multipart/form-data with field name 'file'", nil)
		}
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.Error(c, http.StatusBadRequest, "No file provided — use field name 'file'", nil)
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
	if !allowed[ext] {
		response.Error(c, http.StatusBadRequest, "Only JPG, PNG, WEBP files allowed", nil)
		return
	}

	folder := c.DefaultQuery("folder", "instant_delivery")

	url, err := cloudinary.Upload(file, header.Filename, folder)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Upload failed: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "File uploaded successfully", gin.H{"url": url})
}
