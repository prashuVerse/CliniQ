package handlers

import (
	"log"
	"net/http"
	"strconv"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AskRequest - Doctor requests consent from a patient
func AskRequest(c *gin.Context) {
	var req struct {
		PatientId string `json:"patientid" binding:"required"`
		Reason    string `json:"reason"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Resolve the doctor from the internal ID in the authenticated JWT. Keep
	// the public doctor code out of the authorization identity: it is only
	// unique together with the hospital ID.
	var doctor models.Doctor
	doctorID, err := strconv.ParseUint(c.GetString("doctor_id"), 10, 32)
	doctorIdentifier := c.GetString("doctorid")
	hospitalID := c.GetString("hospital_id")
	if err != nil || doctorID == 0 || doctorIdentifier == "" || hospitalID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Doctor identity missing from token"})
		return
	}
	if err := db.DB.First(&doctor, uint(doctorID)).Error; err != nil || doctor.Doctorid != doctorIdentifier || doctor.HospitalId != hospitalID {
		log.Printf("Doctor not found: %v", err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Doctor not found"})
		return
	}

	// Verify patient exists
	var patient models.User
	if err := db.DB.Where("patient_id = ?", req.PatientId).First(&patient).Error; err != nil {
		log.Printf("Patient not found: %v", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient not found"})
		return
	}

	// Create new consent request
	viewRequest := models.ViewRequest{
		RequestId:   uuid.New().String(),
		Requesterid: doctor.Doctorid,
		DoctorID:    doctor.ID,
		Target_id:   req.PatientId,
		Status:      models.Pending,
	}

	if err := db.DB.Create(&viewRequest).Error; err != nil {
		log.Printf("Error creating consent request: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create consent request"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":    "Consent request sent successfully",
		"request_id": viewRequest.RequestId,
		"status":     viewRequest.Status,
	})
}
