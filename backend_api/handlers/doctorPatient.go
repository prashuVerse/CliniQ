package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GetPatientDataForDoctor returns patient profile data only when an active
// consent or QR access grant authorizes the authenticated doctor.
func GetPatientDataForDoctor(c *gin.Context) {
	doctor, ok := authenticatedDoctor(c)
	if !ok {
		return
	}

	patientID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || patientID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	var patient models.User
	if err := db.DB.First(&patient, uint(patientID)).Error; err != nil {
		// Use the same response as an unauthorized lookup to avoid confirming
		// whether an arbitrary patient ID exists.
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	scope, authorized, err := doctorPatientGrantScope(doctor, patient, "")
	if err != nil {
		log.Printf("Failed to verify doctor access for patient %d: %v", patient.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to retrieve patient data"})
		return
	}
	if !authorized {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    patientDataForScope(patient, scope),
	})
}

// GetPatientByQRToken returns data after the QR token has been scanned by this
// doctor and a matching, unexpired grant exists. Possession of an unscanned QR
// token alone is not sufficient authorization for this endpoint.
func GetPatientByQRToken(c *gin.Context) {
	doctor, ok := authenticatedDoctor(c)
	if !ok {
		return
	}
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Token is required"})
		return
	}

	var accessToken models.TemporaryAccessToken
	if err := db.DB.Where("token = ?", token).First(&accessToken).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}
	if !accessToken.IsUsed || accessToken.DoctorID == nil || *accessToken.DoctorID != doctor.ID || !time.Now().Before(accessToken.ExpiresAt) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	var patient models.User
	if err := db.DB.First(&patient, accessToken.PatientID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	scope, authorized, err := doctorPatientGrantScope(doctor, patient, accessToken.Token)
	if err != nil {
		log.Printf("Failed to verify QR access for patient %d: %v", patient.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to retrieve patient data"})
		return
	}
	if !authorized {
		c.JSON(http.StatusNotFound, gin.H{"error": "Patient data unavailable"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    patientDataForScope(patient, scope),
		"token_info": gin.H{
			"access_level":   scope,
			"remaining_time": accessToken.GetRemainingTime(),
		},
	})
}

// authenticatedDoctor resolves the internal doctor identity from the JWT
// context and verifies its public identifiers against the matching DB row.
func authenticatedDoctor(c *gin.Context) (models.Doctor, bool) {
	doctorID, err := strconv.ParseUint(c.GetString("doctor_id"), 10, 32)
	doctorIdentifier := c.GetString("doctorid")
	hospitalID := c.GetString("hospital_id")
	if err != nil || doctorID == 0 || doctorIdentifier == "" || hospitalID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Doctor identity missing from token"})
		return models.Doctor{}, false
	}

	var doctor models.Doctor
	if err := db.DB.First(&doctor, uint(doctorID)).Error; err != nil || doctor.Doctorid != doctorIdentifier || doctor.HospitalId != hospitalID {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Doctor identity invalid"})
		return models.Doctor{}, false
	}
	return doctor, true
}

// doctorPatientGrantScope accepts only grants linked to a currently accepted
// consent request or to a QR token scanned by this doctor. GORM's default
// scope excludes soft-deleted grants (revoked grants). Consent grants created
// by the existing flow have a zero ExpiresAt, which means no configured expiry;
// QR grants must always have a future expiry.
func doctorPatientGrantScope(doctor models.Doctor, patient models.User, requiredQRToken string) (string, bool, error) {
	doctorID := strconv.FormatUint(uint64(doctor.ID), 10)
	canonicalDoctorIdentity := doctorGrantIdentity(doctor.ID)
	patientDBID := strconv.FormatUint(uint64(patient.ID), 10)
	now := time.Now()

	var grants []models.AcessGrant
	query := db.DB.Where(
		"(owner_id = ? OR owner_id = ?) AND (viewer_id = ? OR viewer_id = ? OR viewer_id = ?)",
		patientDBID, patient.PatientId, canonicalDoctorIdentity, doctorID, doctor.Doctorid,
	)
	if requiredQRToken != "" {
		query = query.Where("access_id = ?", requiredQRToken)
	}
	if err := query.Find(&grants).Error; err != nil {
		return "", false, err
	}

	for _, grant := range grants {
		if grant.ViewerId != canonicalDoctorIdentity && grant.ViewerId != doctorID && grant.ViewerId != doctor.Doctorid {
			continue
		}
		if grant.Scope != "BASIC" && grant.Scope != "FULL" && grant.Scope != "medical_records" {
			continue
		}
		if !grant.ExpiresAt.IsZero() && !now.Before(grant.ExpiresAt) {
			continue
		}

		var consentErr error = gorm.ErrRecordNotFound
		switch grant.ViewerId {
		case canonicalDoctorIdentity:
			var consent models.ViewRequest
			consentErr = db.DB.Where(
				"request_id = ? AND doctor_id = ? AND target_id = ? AND status = ?",
				grant.AccessId, doctor.ID, patient.PatientId, models.Accepted,
			).First(&consent).Error
		case doctor.Doctorid:
			// Older consent grants used doctorid without the hospital. They are
			// safe to honor only while that public ID identifies exactly one doctor.
			var matchingDoctors int64
			if err := db.DB.Model(&models.Doctor{}).Where("doctorid = ?", doctor.Doctorid).Count(&matchingDoctors).Error; err != nil {
				return "", false, err
			}
			if matchingDoctors != 1 {
				continue
			}
			var consent models.ViewRequest
			consentErr = db.DB.Where(
				"request_id = ? AND doctor_id = ? AND requesterid = ? AND target_id = ? AND status = ?",
				grant.AccessId, 0, doctor.Doctorid, patient.PatientId, models.Accepted,
			).First(&consent).Error
		}
		if consentErr == nil {
			if requiredQRToken == "" {
				return grant.Scope, true, nil
			}
			continue
		}
		if !errors.Is(consentErr, gorm.ErrRecordNotFound) {
			return "", false, consentErr
		}

		var qrGrant models.TemporaryAccessToken
		qrErr := db.DB.Where(
			"token = ? AND patient_id = ? AND doctor_id = ? AND is_used = ? AND expires_at > ? AND access_level = ?",
			grant.AccessId, patient.ID, doctor.ID, true, now, grant.Scope,
		).First(&qrGrant).Error
		if qrErr == nil {
			return grant.Scope, true, nil
		}
		if !errors.Is(qrErr, gorm.ErrRecordNotFound) {
			return "", false, qrErr
		}
	}

	return "", false, nil
}

func doctorGrantIdentity(doctorID uint) string {
	return "doctor:" + strconv.FormatUint(uint64(doctorID), 10)
}

func patientDataForScope(patient models.User, scope string) gin.H {
	data := gin.H{
		"name":              patient.UserName,
		"id":                patient.ID,
		"blood_type":        "Unknown", // Not stored in User model
		"allergies":         []string{},
		"conditions":        []string{},
		"email":             "Unknown",
		"phone":             patient.Phoneno,
		"abha_id":           patient.AbhaId,
		"address":           "Unknown",
		"emergency_contact": "Unknown",
		"patient_id":        patient.PatientId,
		"recent_visit":      "Unknown",
	}
	if scope == "FULL" || scope == "medical_records" {
		data["aadhar"] = patient.Aadhar
	}
	return data
}
