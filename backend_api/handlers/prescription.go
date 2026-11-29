package handlers

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/PrasadNaik1310/CliniQ/storage"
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
	// Use the service working directory so local and Render uploads share one path.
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
	uploadID := uuid.NewString()

	file, err := c.FormFile("file")
	if err != nil {
		logPrescriptionUploadFailure(uid, uploadID, "request", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
		return
	}
	if file.Size <= 0 || file.Size > MAX_FILE_SIZE {
		log.Printf("prescription_upload_failed upload_id=%s patient_id=%d stage=validation reason=file_size_invalid size_bytes=%d", uploadID, uid, file.Size)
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
		log.Printf("prescription_upload_failed upload_id=%s patient_id=%d stage=validation reason=unsupported_file_type", uploadID, uid)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Only PDF and TXT files are allowed"})
		return
	}

	storedName := uploadID + ext
	storedPath := ""
	storageProvider := "local"
	objectStore, useObjectStore := storage.FromContext(c.Request.Context())
	if useObjectStore {
		storageProvider = "s3"
	}
	log.Printf("prescription_upload_started upload_id=%s patient_id=%d storage_provider=%s size_bytes=%d", uploadID, uid, storageProvider, file.Size)
	if useObjectStore {
		storedPath = filepath.ToSlash(filepath.Join("prescriptions", strconv.FormatUint(uint64(uid), 10), storedName))
		openedFile, err := file.Open()
		if err != nil {
			logPrescriptionUploadFailure(uid, uploadID, "open_upload", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to open uploaded file"})
			return
		}
		contentType := ALLOWED_TEXT
		if fileType == "pdf" {
			contentType = ALLOWED_PDF
		}
		err = objectStore.Put(c.Request.Context(), storedPath, openedFile, file.Size, contentType)
		_ = openedFile.Close()
		if err != nil {
			logPrescriptionUploadFailure(uid, uploadID, "object_store", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to store uploaded file"})
			return
		}
	} else {
		dir := prescriptionUploadDir()
		if err := os.MkdirAll(dir, 0o750); err != nil {
			logPrescriptionUploadFailure(uid, uploadID, "create_upload_directory", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create upload directory"})
			return
		}
		storedPath = filepath.Join(dir, storedName)
		if err := c.SaveUploadedFile(file, storedPath); err != nil {
			logPrescriptionUploadFailure(uid, uploadID, "local_store", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
			return
		}
	}
	log.Printf("prescription_upload_storage_succeeded upload_id=%s patient_id=%d storage_provider=%s size_bytes=%d", uploadID, uid, storageProvider, file.Size)

	prescription := models.Prescription{
		UserID:          uid,
		FileName:        filepath.Base(file.Filename),
		FilePath:        storedPath,
		StorageProvider: storageProvider,
		FileType:        fileType,
		FileSize:        file.Size,
		UploadDate:      time.Now().UTC().Format(time.RFC3339),
		Description:     c.PostForm("description"),
	}
	if err := db.DB.Create(&prescription).Error; err != nil {
		if useObjectStore {
			if cleanupErr := objectStore.Delete(c.Request.Context(), storedPath); cleanupErr != nil {
				log.Printf("Failed to clean up unreferenced prescription object %s: %v", storedPath, cleanupErr)
			}
		} else {
			_ = os.Remove(storedPath)
		}
		logPrescriptionUploadFailure(uid, uploadID, "database", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save prescription record"})
		return
	}
	log.Printf("prescription_upload_succeeded upload_id=%s patient_id=%d prescription_id=%d storage_provider=%s size_bytes=%d", uploadID, uid, prescription.ID, storageProvider, prescription.FileSize)

	c.JSON(http.StatusCreated, gin.H{
		"message":         "Prescription uploaded successfully",
		"prescription_id": prescription.ID,
		"file_name":       prescription.FileName,
		"file_type":       prescription.FileType,
		"upload_date":     prescription.UploadDate,
	})
}

func logPrescriptionUploadFailure(patientID uint, uploadID string, stage string, err error) {
	log.Printf("prescription_upload_failed upload_id=%s patient_id=%d stage=%s error=%q", uploadID, patientID, stage, err)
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
	if prescription.StorageProvider == "s3" {
		if store, ok := storage.FromContext(c.Request.Context()); ok {
			if err := store.Delete(c.Request.Context(), prescription.FilePath); err != nil {
				log.Printf("Failed to remove prescription object %s: %v", prescription.FilePath, err)
			}
		} else {
			log.Printf("Prescription %d uses object storage but no object store is configured", prescription.ID)
		}
	} else if err := os.Remove(prescription.FilePath); err != nil && !os.IsNotExist(err) {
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
	contentDisposition := fmt.Sprintf("attachment; filename=%q", filepath.Base(prescription.FileName))
	if prescription.StorageProvider == "s3" {
		store, ok := storage.FromContext(c.Request.Context())
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Object storage is unavailable"})
			return
		}
		object, err := store.Get(c.Request.Context(), prescription.FilePath)
		if err != nil {
			log.Printf("Failed to read prescription object %s: %v", prescription.FilePath, err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to retrieve medical record"})
			return
		}
		defer object.Body.Close()
		if object.ContentType != "" {
			contentType = object.ContentType
		}
		c.DataFromReader(http.StatusOK, object.Size, contentType, object.Body, map[string]string{"Content-Disposition": contentDisposition})
		return
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", contentDisposition)
	c.File(prescription.FilePath)
}

func readPrescriptionContents(ctx context.Context, prescription models.Prescription, uploadDir string, objectStore storage.ObjectStore) ([]byte, error) {
	if prescription.StorageProvider != "s3" {
		path := filepath.Clean(prescription.FilePath)
		if !filepath.IsAbs(path) && filepath.Dir(path) == "." {
			path = filepath.Join(uploadDir, path)
		}
		return os.ReadFile(path)
	}
	if objectStore == nil {
		return nil, fmt.Errorf("object storage is unavailable")
	}
	object, err := objectStore.Get(ctx, prescription.FilePath)
	if err != nil {
		return nil, err
	}
	defer object.Body.Close()
	contents, err := io.ReadAll(io.LimitReader(object.Body, maxGeminiInputBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(contents)) > maxGeminiInputBytes {
		return nil, fmt.Errorf("record exceeds the 15MB analysis limit")
	}
	return contents, nil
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
