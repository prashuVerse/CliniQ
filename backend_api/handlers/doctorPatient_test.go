package handlers

import (
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/middleware"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	doctorPatientTestDoctorID   = uint(7)
	doctorPatientTestPatientID  = uint(42)
	doctorPatientTestDoctorKey  = "DOC-A"
	doctorPatientTestPatientKey = "PAT-42"
)

func TestGetPatientDataForDoctorRequiresMatchingActiveGrant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	tests := []struct {
		name             string
		requestedID      string
		grantRows        [][]any
		wantConsentCheck bool
		consentID        string
		consentStatus    string
		legacyDoctors    int64
		legacyGrant      bool
		wantStatus       int
		wantAadhar       bool
	}{
		{
			name:             "authorized doctor can access consented patient",
			requestedID:      "42",
			grantRows:        [][]any{doctorPatientGrantRow("request-1", "DOC-A", "PAT-42", "medical_records", time.Time{})},
			wantConsentCheck: true,
			consentID:        "request-1",
			consentStatus:    "Accepted",
			legacyDoctors:    1,
			legacyGrant:      true,
			wantStatus:       http.StatusOK,
			wantAadhar:       true,
		},
		{
			name:             "authorized doctor can access consent grant with canonical identity",
			requestedID:      "42",
			grantRows:        [][]any{doctorPatientGrantRow("request-canonical", "doctor:7", "PAT-42", "medical_records", time.Time{})},
			wantConsentCheck: true,
			consentID:        "request-canonical",
			consentStatus:    "Accepted",
			wantStatus:       http.StatusOK,
			wantAadhar:       true,
		},
		{
			name:        "doctor without a grant is denied",
			requestedID: "42",
			wantStatus:  http.StatusNotFound,
		},
		{
			name:        "grant for another doctor does not authorize this doctor",
			requestedID: "42",
			// Model a grant row for Doctor B even if it appears in the query
			// result; the handler must independently match Doctor A's JWT identity.
			grantRows:  [][]any{doctorPatientGrantRow("request-b", "DOC-B", "PAT-42", "medical_records", time.Time{})},
			wantStatus: http.StatusNotFound,
		},
		{
			name:          "legacy grant is denied when public doctor ID is shared across hospitals",
			requestedID:   "42",
			grantRows:     [][]any{doctorPatientGrantRow("request-duplicate", "DOC-A", "PAT-42", "medical_records", time.Time{})},
			legacyDoctors: 2,
			wantStatus:    http.StatusNotFound,
		},
		{
			name:        "expired grant is denied",
			requestedID: "42",
			grantRows:   [][]any{doctorPatientGrantRow("request-expired", "DOC-A", "PAT-42", "FULL", now.Add(-time.Minute))},
			wantStatus:  http.StatusNotFound,
		},
		{
			name:        "soft-deleted grant is revoked",
			requestedID: "42",
			// GORM excludes soft-deleted rows from the normal grant query.
			wantStatus: http.StatusNotFound,
		},
		{
			name:        "manipulated patient ID cannot reuse another patient's grant",
			requestedID: "43",
			wantStatus:  http.StatusNotFound,
		},
		{
			name:             "rejected consent no longer authorizes access",
			requestedID:      "42",
			grantRows:        [][]any{doctorPatientGrantRow("request-rejected", "DOC-A", "PAT-42", "medical_records", time.Time{})},
			wantConsentCheck: true,
			consentID:        "request-rejected",
			consentStatus:    "Rejected",
			legacyDoctors:    1,
			legacyGrant:      true,
			wantStatus:       http.StatusNotFound,
		},
		{
			name:             "basic scope omits aadhar",
			requestedID:      "42",
			grantRows:        [][]any{doctorPatientGrantRow("request-basic", "DOC-A", "PAT-42", "BASIC", time.Time{})},
			wantConsentCheck: true,
			consentID:        "request-basic",
			consentStatus:    "Accepted",
			legacyDoctors:    1,
			legacyGrant:      true,
			wantStatus:       http.StatusOK,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mock, cleanup := setupDoctorPatientMockDB(t)
			defer cleanup()
			mockDoctorLookup(mock)
			patientID := test.requestedID
			mockPatientLookup(mock, patientID)
			mockGrantLookup(mock, patientID, fmt.Sprintf("PAT-%s", patientID), test.grantRows)
			if test.wantConsentCheck {
				if test.legacyGrant {
					mockLegacyDoctorCount(mock, test.legacyDoctors)
				}
				mockConsentLookup(mock, test.consentID, test.consentStatus, test.legacyGrant)
				if test.name == "rejected consent no longer authorizes access" {
					mockQRLookupNotFound(mock, "request-rejected", doctorPatientTestPatientID, doctorPatientTestDoctorID, "medical_records")
				}
			} else if test.legacyDoctors > 0 {
				mockLegacyDoctorCount(mock, test.legacyDoctors)
			}

			router := gin.New()
			router.GET("/doctor/patient/:id", middlewareForDoctorPatientTest(t, GetPatientDataForDoctor)...)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/doctor/patient/"+patientID, nil)
			request.Header.Set("Authorization", "Bearer "+doctorPatientTestToken(t, doctorPatientTestDoctorID, doctorPatientTestDoctorKey))
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if test.wantStatus != http.StatusOK && (strings.Contains(recorder.Body.String(), "aadhar") || strings.Contains(recorder.Body.String(), "PAT-42")) {
				t.Fatalf("unauthorized response exposed patient data: %s", recorder.Body.String())
			}
			if test.wantAadhar && !strings.Contains(recorder.Body.String(), `"aadhar":"123456789012"`) {
				t.Fatalf("authorized full-scope response omitted Aadhar: %s", recorder.Body.String())
			}
			if test.name == "basic scope omits aadhar" && strings.Contains(recorder.Body.String(), "aadhar") {
				t.Fatalf("basic-scope response exposed Aadhar: %s", recorder.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGetPatientByQRTokenRequiresScannedTokenBoundToDoctor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, scanned := range []bool{false, true} {
		t.Run(fmt.Sprintf("scanned=%t", scanned), func(t *testing.T) {
			mock, cleanup := setupDoctorPatientMockDB(t)
			defer cleanup()
			mockDoctorLookup(mock)
			mock.ExpectQuery(`SELECT \* FROM "temporary_access_tokens".*`).
				WithArgs("qr-token", 1).
				WillReturnRows(sqlmock.NewRows([]string{"id", "patient_id", "doctor_id", "token", "expires_at", "is_used", "access_level"}).AddRow(5, 42, doctorPatientTestDoctorID, "qr-token", time.Now().Add(time.Hour), scanned, "FULL"))
			if scanned {
				mockPatientLookup(mock, "42")
				mockGrantLookup(mock, "42", "PAT-42", [][]any{doctorPatientGrantRow("qr-token", "7", "42", "FULL", time.Now().Add(time.Hour))}, "qr-token")
				mockQRLookup(mock, "qr-token", doctorPatientTestPatientID, doctorPatientTestDoctorID, "FULL")
			}

			router := gin.New()
			router.GET("/doctor/patient-by-qr", middlewareForDoctorPatientTest(t, GetPatientByQRToken)...)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/doctor/patient-by-qr?token=qr-token", nil)
			request.Header.Set("Authorization", "Bearer "+doctorPatientTestToken(t, doctorPatientTestDoctorID, doctorPatientTestDoctorKey))
			router.ServeHTTP(recorder, request)

			want := http.StatusNotFound
			if scanned {
				want = http.StatusOK
			}
			if recorder.Code != want {
				t.Fatalf("status = %d, want %d; body: %s", recorder.Code, want, recorder.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func setupDoctorPatientMockDB(t *testing.T) (sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		sqlDB.Close()
		t.Fatal(err)
	}
	previousDB := db.DB
	db.DB = gormDB
	return mock, func() {
		db.DB = previousDB
		_ = sqlDB.Close()
	}
}

func mockDoctorLookup(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT \* FROM "doctors".*`).
		WithArgs(int64(doctorPatientTestDoctorID), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "doctorid", "hospital_id"}).AddRow(doctorPatientTestDoctorID, doctorPatientTestDoctorKey, "HOSP-1"))
}

func mockPatientLookup(mock sqlmock.Sqlmock, patientID string) {
	id, _ := strconv.ParseUint(patientID, 10, 32)
	mock.ExpectQuery(`SELECT \* FROM "users".*`).
		WithArgs(int64(id), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_name", "patient_id", "phoneno", "abha_id", "aadhar"}).
			AddRow(id, "Test Patient", fmt.Sprintf("PAT-%d", id), "9999999999", "ABHA-1", "123456789012"))
}

func mockGrantLookup(mock sqlmock.Sqlmock, patientID, patientKey string, rows [][]any, accessID ...string) {
	result := sqlmock.NewRows([]string{"id", "access_id", "viewer_id", "owner_id", "scope", "expires_at", "deleted_at"})
	for _, row := range rows {
		values := make([]driver.Value, len(row))
		for index, value := range row {
			values[index] = value
		}
		result.AddRow(values...)
	}
	args := []driver.Value{patientID, patientKey, "doctor:7", "7", "DOC-A"}
	if len(accessID) > 0 {
		args = append(args, accessID[0])
	}
	mock.ExpectQuery(`SELECT \* FROM "acess_grants".*`).
		WithArgs(args...).
		WillReturnRows(result)
}

func doctorPatientGrantRow(accessID, viewerID, ownerID, scope string, expiresAt time.Time) []any {
	return []any{int64(1), accessID, viewerID, ownerID, scope, expiresAt, nil}
}

func mockLegacyDoctorCount(mock sqlmock.Sqlmock, count int64) {
	mock.ExpectQuery(`SELECT count\(\*\) FROM "doctors".*`).
		WithArgs("DOC-A").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

func mockConsentLookup(mock sqlmock.Sqlmock, requestID, status string, legacy bool) {
	rows := sqlmock.NewRows([]string{"id", "request_id", "requesterid", "doctor_id", "target_id", "status"})
	args := []driver.Value{requestID}
	query := `SELECT \* FROM "view_requests".*`
	doctorID := int64(doctorPatientTestDoctorID)
	requesterID := doctorGrantIdentity(doctorPatientTestDoctorID)
	if legacy {
		doctorID = 0
		requesterID = doctorPatientTestDoctorKey
		query = `SELECT \* FROM "view_requests".*`
		args = append(args, doctorID, requesterID)
	} else {
		args = append(args, doctorID)
	}
	args = append(args, doctorPatientTestPatientKey, "Accepted", int64(1))
	if status == "Accepted" {
		rows.AddRow(1, requestID, requesterID, doctorID, doctorPatientTestPatientKey, status)
	}
	mock.ExpectQuery(query).
		WithArgs(args...).
		WillReturnRows(rows)
}

func mockQRLookupNotFound(mock sqlmock.Sqlmock, token string, patientID, doctorID uint, scope string) {
	mock.ExpectQuery(`SELECT \* FROM "temporary_access_tokens".*`).
		WithArgs(token, int64(patientID), int64(doctorID), true, sqlmock.AnyArg(), scope, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
}

func mockQRLookup(mock sqlmock.Sqlmock, token string, patientID, doctorID uint, scope string) {
	mock.ExpectQuery(`SELECT \* FROM "temporary_access_tokens".*`).
		WithArgs(token, int64(patientID), int64(doctorID), true, sqlmock.AnyArg(), scope, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "token"}).AddRow(5, token))
}

func middlewareForDoctorPatientTest(t *testing.T, handler gin.HandlerFunc) []gin.HandlerFunc {
	t.Helper()
	t.Setenv("JWT_SECRET", "doctor-patient-test-secret")
	return []gin.HandlerFunc{middleware.AuthMiddleware(), middleware.DoctorOnly(), handler}
}

func doctorPatientTestToken(t *testing.T, doctorID uint, doctorIdentifier string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"role":        "doctor",
		"doctor_id":   fmt.Sprintf("%d", doctorID),
		"doctorid":    doctorIdentifier,
		"hospital_id": "HOSP-1",
		"exp":         time.Now().Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		t.Fatal(err)
	}
	return signed
}
