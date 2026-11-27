package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestNumericIDString(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		want  string
		ok    bool
	}{
		{"string", "42", "42", true},
		{"float claim", float64(42), "42", true},
		{"integer", 42, "42", true},
		{"zero", float64(0), "", false},
		{"fraction", float64(1.5), "", false},
		{"nonnumeric", "patient-42", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := numericIDString(tt.value)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("numericIDString(%v) = (%q, %v), want (%q, %v)", tt.value, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestAuthAndRoleMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test-secret-for-auth")
	r := gin.New()
	r.GET("/patient", AuthMiddleware(), PatientOnly(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.GetString("user_id"), "patient_id": c.GetString("patient_id")})
	})
	r.GET("/doctor", AuthMiddleware(), DoctorOnly(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.GetString("doctor_id"), "doctorid": c.GetString("doctorid")})
	})

	patientToken := signedToken(t, jwt.MapClaims{"role": "patient", "user_id": float64(12), "patient_id": "PAT-12"})
	doctorToken := signedToken(t, jwt.MapClaims{"role": "doctor", "doctor_id": "34", "doctorid": "DOC-34"})
	legacyToken := signedToken(t, jwt.MapClaims{"user_id": float64(12), "patient_id": "PAT-12"})

	assertRequest(t, r, "/patient", patientToken, http.StatusOK, `"id":"12"`)
	assertRequest(t, r, "/doctor", doctorToken, http.StatusOK, `"id":"34"`)
	assertRequest(t, r, "/patient", doctorToken, http.StatusForbidden, "")
	assertRequest(t, r, "/doctor", patientToken, http.StatusForbidden, "")
	assertRequest(t, r, "/patient", legacyToken, http.StatusUnauthorized, "")
	assertRequest(t, r, "/patient", "", http.StatusUnauthorized, "")
}

func signedToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func assertRequest(t *testing.T, r http.Handler, path, token string, status int, bodyPart string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	r.ServeHTTP(response, req)
	if response.Code != status {
		t.Fatalf("GET %s status = %d, want %d (body %s)", path, response.Code, status, response.Body.String())
	}
	if bodyPart != "" && !contains(response.Body.String(), bodyPart) {
		t.Fatalf("GET %s body %q does not contain %q", path, response.Body.String(), bodyPart)
	}
}

func contains(value, part string) bool {
	return strings.Contains(value, part)
}
