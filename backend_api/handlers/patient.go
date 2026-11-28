package handlers

import (
	"net/http"
	"strconv"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
)

func PatientRegister(c *gin.Context) {
	var Patient models.User

	if err := c.ShouldBindJSON(&Patient); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	//hashedPassword, err := bcrypt.GenerateFromPassword([]byte(Patient.password),bcrypt.DefaultCost)

	if err := db.DB.Create(&Patient).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "User created successfully"})
}

// GetMyProfile returns the authenticated patient's own profile fields.
func GetMyProfile(c *gin.Context) {
	userID := c.GetString("user_id")
	uid, err := strconv.ParseUint(userID, 10, 32)
	if err != nil || uid == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Patient identity missing from token"})
		return
	}

	var patient models.User
	if err := db.DB.Select("id", "user_name", "patient_id", "phoneno", "abha_id").First(&patient, uint(uid)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient profile not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":    patient.ID,
		"patient_id": patient.PatientId,
		"name":       patient.UserName,
		"phone":      patient.Phoneno,
		"abha_id":    patient.AbhaId,
	})
}
