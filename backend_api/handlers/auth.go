package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/xlzd/gotp"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	patientOTPValidity       = 5 * time.Minute
	patientOTPAttemptLimit   = 5
	patientOTPRequestLimit   = 3
	patientOTPRequestWindow  = 10 * time.Minute
	patientOTPCodeUpperBound = 1_000_000
)

/*func Register(c *gin.Context) {
	var user models.User

	if err := c.ShouldBindJSON(&user); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}
	user.Password = string(hashedPassword)

	// Save user
	if err := db.DB.Create(&user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "User created successfully"})
}
*/

func RequestPatientOTP(c *gin.Context) {
	var request struct {
		Phone string `json:"phone" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Phone number is required"})
		return
	}
	request.Phone = strings.TrimSpace(request.Phone)
	if request.Phone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Phone number is required"})
		return
	}

	debugMode, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("OTP_DEBUG_MODE")))
	if err != nil || !debugMode {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Patient OTP delivery is not configured"})
		return
	}

	var patient models.User
	if err := db.DB.Where("phoneno = ?", request.Phone).First(&patient).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Print("Cannot issue patient OTP: JWT_SECRET is not configured")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Authentication is not configured"})
		return
	}

	code, err := generatePatientOTP()
	if err != nil {
		log.Printf("Failed to generate patient OTP for patient %d: %v", patient.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not generate verification code"})
		return
	}
	now := time.Now().UTC()
	challenge := models.PatientOTPChallenge{
		ChallengeID: uuid.NewString(),
		PatientID:   patient.ID,
		ExpiresAt:   now.Add(patientOTPValidity),
	}
	challenge.CodeHash = patientOTPHash(challenge.ChallengeID, patient.ID, code, secret)

	rateLimited := false
	err = db.DB.Transaction(func(tx *gorm.DB) error {
		var lockedPatient models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&lockedPatient, patient.ID).Error; err != nil {
			return err
		}
		var recentRequests int64
		if err := tx.Model(&models.PatientOTPChallenge{}).
			Where("patient_id = ? AND created_at > ?", patient.ID, now.Add(-patientOTPRequestWindow)).
			Count(&recentRequests).Error; err != nil {
			return err
		}
		if recentRequests >= patientOTPRequestLimit {
			rateLimited = true
			return nil
		}
		if err := tx.Model(&models.PatientOTPChallenge{}).
			Where("patient_id = ? AND used_at IS NULL", patient.ID).
			Update("used_at", now).Error; err != nil {
			return err
		}
		return tx.Create(&challenge).Error
	})
	if err != nil {
		log.Printf("Failed to create patient OTP challenge for patient %d: %v", patient.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create verification code"})
		return
	}
	if rateLimited {
		c.Header("Retry-After", strconv.Itoa(int(patientOTPRequestWindow.Seconds())))
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many verification code requests. Try again later."})
		return
	}

	log.Printf("patient_otp_issued patient_id=%d challenge_id=%s expires_at=%s debug_mode=true", patient.ID, challenge.ChallengeID, challenge.ExpiresAt.Format(time.RFC3339))
	// This demo-only code is exposed to the browser only when OTP_DEBUG_MODE=true.
	c.JSON(http.StatusOK, gin.H{
		"message":      "Demo verification code created",
		"challenge_id": challenge.ChallengeID,
		"expires_at":   challenge.ExpiresAt,
		"debug_otp":    code,
	})
}

func PatientLogin(c *gin.Context) {
	var credentials struct {
		Phone       string `json:"phone" binding:"required"`
		ChallengeID string `json:"challenge_id" binding:"required"`
		OTP         string `json:"otp" binding:"required"`
	}
	if err := c.ShouldBindJSON(&credentials); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Phone, challenge ID, and verification code are required"})
		return
	}
	credentials.Phone = strings.TrimSpace(credentials.Phone)
	credentials.ChallengeID = strings.TrimSpace(credentials.ChallengeID)
	if !validPatientOTP(credentials.OTP) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired verification code"})
		return
	}

	var patient models.User
	if err := db.DB.Where("phoneno = ?", credentials.Phone).First(&patient).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Print("JWT_SECRET not found in environment")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Authentication is not configured"})
		return
	}

	verified := false
	now := time.Now().UTC()
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var challenge models.PatientOTPChallenge
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("challenge_id = ? AND patient_id = ?", credentials.ChallengeID, patient.ID).
			First(&challenge).Error; err != nil {
			return err
		}

		accepted, attempts, usedAt := evaluatePatientOTP(challenge, credentials.OTP, secret, now)
		updates := map[string]interface{}{}
		if attempts != challenge.Attempts {
			updates["attempts"] = attempts
		}
		if usedAt != nil && challenge.UsedAt == nil {
			updates["used_at"] = usedAt
		}
		if len(updates) > 0 {
			if err := tx.Model(&challenge).Updates(updates).Error; err != nil {
				return err
			}
		}
		verified = accepted
		return nil
	})
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("Failed to verify patient OTP for patient %d: %v", patient.ID, err)
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired verification code"})
		return
	}
	if !verified {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired verification code"})
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role":       "patient",
		"user_id":    fmt.Sprintf("%d", patient.ID),
		"patient_id": patient.PatientId,
		"exp":        time.Now().Add(time.Hour * 24).Unix(),
	})
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		log.Printf("Failed to sign token: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	log.Printf("Patient login succeeded after OTP verification: patient_id=%d", patient.ID)

	c.JSON(http.StatusOK, gin.H{
		"token": tokenString,
		"user": gin.H{
			"user_id":    patient.ID,
			"patient_id": patient.PatientId,
			"phone":      patient.Phoneno,
		},
	})
}

func generatePatientOTP() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(patientOTPCodeUpperBound))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", value.Int64()), nil
}

func validPatientOTP(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func patientOTPHash(challengeID string, patientID uint, code, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s:%d:%s", challengeID, patientID, code)
	return hex.EncodeToString(mac.Sum(nil))
}

func evaluatePatientOTP(challenge models.PatientOTPChallenge, submittedCode, secret string, now time.Time) (accepted bool, attempts int, usedAt *time.Time) {
	if challenge.UsedAt != nil {
		return false, challenge.Attempts, nil
	}
	if !now.Before(challenge.ExpiresAt) || challenge.Attempts >= patientOTPAttemptLimit {
		return false, challenge.Attempts, &now
	}
	expected := patientOTPHash(challenge.ChallengeID, challenge.PatientID, submittedCode, secret)
	if hmac.Equal([]byte(challenge.CodeHash), []byte(expected)) {
		return true, challenge.Attempts, &now
	}
	attempts = challenge.Attempts + 1
	if attempts >= patientOTPAttemptLimit {
		return false, attempts, &now
	}
	return false, attempts, nil
}

func DoctorLogin(c *gin.Context) {
	var credentials struct {
		DoctorId   string `json:"doctorid" binding:"required"`
		HospitalId string `json:"hospitalid" `
		Password   string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&credentials); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Printf("Login attempt for Doctor: %s from Hospital: %s", credentials.DoctorId, credentials.HospitalId)

	var doctor models.Doctor
	if err := db.DB.Where("doctorid = ? AND hospital_id = ?", credentials.DoctorId, credentials.HospitalId).First(&doctor).Error; err != nil {
		log.Printf("Doctor not found: %s", credentials.DoctorId)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(doctor.Password), []byte(credentials.Password)); err != nil {
		log.Printf("Password mismatch for doctor: %s", credentials.DoctorId)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	// Get JWT secret from environment
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Printf("JWT_SECRET not found in environment")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "JWT secret not configured"})
		return
	}

	// Generate token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role":        "doctor",
		"doctor_id":   fmt.Sprintf("%d", doctor.ID),
		"doctorid":    doctor.Doctorid,
		"doctor_name": doctor.DoctorName,
		"hospital_id": doctor.HospitalId,
		"exp":         time.Now().Add(time.Hour * 24).Unix(),
	})

	tokenString, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		log.Printf("Failed to sign token: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	log.Printf("Token generated successfully for doctor: %s", credentials.DoctorId)

	c.JSON(http.StatusOK, gin.H{
		"token": tokenString,
		"doctor": gin.H{
			"doctor_id":   doctor.ID,
			"doctorid":    doctor.Doctorid,
			"doctor_name": doctor.DoctorName,
			"hospital_id": doctor.HospitalId,
		},
	})
}

func VerifyTotp(secret string, inputOtp string) bool {
	totp := gotp.NewDefaultTOTP(secret)
	//now := totp.Now()
	timeStamp := int64(time.Now().Unix())
	err := totp.Verify(inputOtp, timeStamp)
	if err == false {
		fmt.Println("Error verifying otp ,", err)
		return false
	}
	return true
}
