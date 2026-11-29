package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	RolePatient = "patient"
	RoleDoctor  = "doctor"
)

// AuthMiddleware validates a signed JWT and normalizes its identity claims.
// The context IDs are decimal strings regardless of the JSON number encoding
// used by older tokens.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header"})
			return
		}

		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Server configuration error"})
			return
		}

		claims := jwt.MapClaims{}
		token, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(secret), nil
		}, jwt.WithValidMethods([]string{"HS256", "HS384", "HS512"}))
		if err != nil || token == nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
			return
		}

		role, ok := claims["role"].(string)
		if !ok || (role != RolePatient && role != RoleDoctor) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token identity"})
			return
		}
		identityClaim := "user_id"
		if role == RoleDoctor {
			identityClaim = "doctor_id"
		}
		identity, ok := numericIDString(claims[identityClaim])
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token identity"})
			return
		}

		c.Set("claims", claims)
		c.Set("role", role)
		c.Set(identityClaim, identity)
		// Keep the legacy user_id context key for handlers shared by patient-only routes.
		if role == RolePatient {
			c.Set("user_id", identity)
		}
		if role == RoleDoctor {
			c.Set("doctor_id", identity)
			if hospitalID, ok := claims["hospital_id"].(string); ok {
				c.Set("hospital_id", hospitalID)
			}
		}
		if v, ok := claims["patient_id"].(string); ok {
			c.Set("patient_id", v)
		}
		if v, ok := claims["doctorid"].(string); ok {
			c.Set("doctorid", v)
		}
		c.Next()
	}
}

func numericIDString(value interface{}) (string, bool) {
	switch v := value.(type) {
	case string:
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil || n == 0 {
			return "", false
		}
		return strconv.FormatUint(n, 10), true
	case float64:
		if v <= 0 || v != float64(uint64(v)) {
			return "", false
		}
		return strconv.FormatUint(uint64(v), 10), true
	case json.Number:
		n, err := strconv.ParseUint(v.String(), 10, 64)
		if err != nil || n == 0 {
			return "", false
		}
		return strconv.FormatUint(n, 10), true
	case uint:
		if v == 0 {
			return "", false
		}
		return strconv.FormatUint(uint64(v), 10), true
	case uint64:
		if v == 0 {
			return "", false
		}
		return strconv.FormatUint(v, 10), true
	case int:
		if v <= 0 {
			return "", false
		}
		return strconv.Itoa(v), true
	default:
		return "", false
	}
}

func requireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("Only %ss can access this endpoint", role)})
			return
		}
		c.Next()
	}
}

func PatientOnly() gin.HandlerFunc { return requireRole(RolePatient) }
func DoctorOnly() gin.HandlerFunc  { return requireRole(RoleDoctor) }
