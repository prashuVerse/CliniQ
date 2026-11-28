package handlers

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	MAX_FILE_SIZE = 10 * 1024 * 1024 // 10 MB
	UPLOAD_DIR    = "./uploads"
	ALLOWED_PDF   = "application/pdf"
	ALLOWED_TEXT  = "text/plain"
)

type PrescriptionResponse struct {
	ID          uint   `json:"id"`
	FileName    string `json:"file_name"`
	FileType    string `json:"file_type"`
	FileSize    int64  `json:"file_size"`
	UploadDate  string `json:"upload_date"`
	Description string `json:"description"`
}

func prescriptionUploadDir() string {
	if dir := strings.TrimSpace(os.Getenv("PRESCRIPTION_UPLOAD_DIR")); dir != "" {
		return filepath.Clean(dir)
	}
	return UPLOAD_DIR
}

func authenticatedPatientID(c *gin.Context) (uint, bool) {
	uid, err := strconv.ParseUint(c.GetString("user_id"), 10, 32)
	if err != nil || uid == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Patient identity missing from token"})
		return 0, false
	}
	return uint(uid), true
}

func UploadPrescription(c *gin.Context) {
	uid, ok := authenticatedPatientID(c)
	if !ok {
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
		return
	}
	if file.Size <= 0 || file.Size > MAX_FILE_SIZE {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File size must be between 1 byte and 10MB"})
		return
	}

	ext := strings.ToLower(filepath.Ext(filepath.Base(file.Filename)))
	fileType := ""
	switch ext {
	case ".pdf":
		fileType = "pdf"
	case ".txt":
		fileType = "txt"
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Only PDF and TXT files are allowed"})
		return
	}

	dir := prescriptionUploadDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		log.Printf("Failed to create prescription upload directory: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create upload directory"})
		return
	}
	storedName := uuid.NewString() + ext
	storedPath := filepath.Join(dir, storedName)
	if err := c.SaveUploadedFile(file, storedPath); err != nil {
		log.Printf("Failed to save prescription file: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
		return
	}

	prescription := models.Prescription{
		UserID:      uid,
		FileName:    filepath.Base(file.Filename),
		FilePath:    storedPath,
		FileType:    fileType,
		FileSize:    file.Size,
		UploadDate:  time.Now().UTC().Format(time.RFC3339),
		Description: c.PostForm("description"),
	}
	if err := db.DB.Create(&prescription).Error; err != nil {
		_ = os.Remove(storedPath)
		log.Printf("Failed to save prescription record: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save prescription record"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":         "Prescription uploaded successfully",
		"prescription_id": prescription.ID,
		"file_name":       prescription.FileName,
		"file_type":       prescription.FileType,
		"upload_date":     prescription.UploadDate,
	})
}

func GetPrescriptions(c *gin.Context) {
	uid, ok := authenticatedPatientID(c)
	if !ok {
		return
	}

	var prescriptions []models.Prescription
	if err := db.DB.Where("user_id = ?", uid).Order("created_at DESC").Find(&prescriptions).Error; err != nil {
		log.Printf("Failed to retrieve prescriptions for patient %d: %v", uid, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve prescriptions"})
		return
	}

	items := make([]PrescriptionResponse, 0, len(prescriptions))
	for _, prescription := range prescriptions {
		items = append(items, toPrescriptionResponse(prescription))
	}
	c.JSON(http.StatusOK, gin.H{"prescriptions": items, "total": len(items)})
}

func DeletePrescription(c *gin.Context) {
	uid, ok := authenticatedPatientID(c)
	if !ok {
		return
	}

	var prescription models.Prescription
	if err := db.DB.Where("id = ? AND user_id = ?", c.Param("id"), uid).First(&prescription).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Prescription not found"})
		return
	}
	if err := db.DB.Delete(&prescription).Error; err != nil {
		log.Printf("Failed to delete prescription %d: %v", prescription.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete prescription"})
		return
	}
	if err := os.Remove(prescription.FilePath); err != nil && !os.IsNotExist(err) {
		// The record is deleted from the database; keep an orphaned file failure
		// from turning a successful record deletion into an ambiguous response.
		log.Printf("Failed to remove prescription file %s: %v", prescription.FilePath, err)
	}
	c.JSON(http.StatusOK, gin.H{"message": "Prescription deleted successfully"})
}

func DownloadPrescription(c *gin.Context) {
	uid, ok := authenticatedPatientID(c)
	if !ok {
		return
	}

	var prescription models.Prescription
	if err := db.DB.Where("id = ? AND user_id = ?", c.Param("id"), uid).First(&prescription).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Prescription not found"})
		return
	}
	contentType := "application/octet-stream"
	if prescription.FileType == "pdf" {
		contentType = ALLOWED_PDF
	} else if prescription.FileType == "txt" {
		contentType = ALLOWED_TEXT
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(prescription.FileName)))
	c.File(prescription.FilePath)
}

func toPrescriptionResponse(prescription models.Prescription) PrescriptionResponse {
	return PrescriptionResponse{
		ID:          prescription.ID,
		FileName:    prescription.FileName,
		FileType:    prescription.FileType,
		FileSize:    prescription.FileSize,
		UploadDate:  prescription.UploadDate,
		Description: prescription.Description,
	}
}
