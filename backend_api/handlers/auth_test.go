package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
)

func TestGeneratePatientOTPReturnsSixDigits(t *testing.T) {
	for range 25 {
		code, err := generatePatientOTP()
		if err != nil {
			t.Fatal(err)
		}
		if !validPatientOTP(code) {
			t.Fatalf("generated OTP %q is not six digits", code)
		}
	}
}

func TestValidPatientOTPFormat(t *testing.T) {
	for _, test := range []struct {
		code string
		want bool
	}{
		{code: "000001", want: true},
		{code: "123456", want: true},
		{code: "1234", want: false},
		{code: "1234567", want: false},
		{code: "12a456", want: false},
	} {
		if got := validPatientOTP(test.code); got != test.want {
			t.Errorf("validPatientOTP(%q) = %v, want %v", test.code, got, test.want)
		}
	}
}

func TestEvaluatePatientOTP(t *testing.T) {
	const secret = "test-jwt-secret"
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)
	base := models.PatientOTPChallenge{
		ChallengeID: "challenge-123",
		PatientID:   42,
		CodeHash:    patientOTPHash("challenge-123", 42, "001234", secret),
		ExpiresAt:   now.Add(time.Minute),
	}

	tests := []struct {
		name              string
		challenge         models.PatientOTPChallenge
		submitted         string
		wantAccepted      bool
		wantAttempts      int
		wantUsedAtPresent bool
	}{
		{name: "correct and unused code", challenge: base, submitted: "001234", wantAccepted: true, wantUsedAtPresent: true},
		{name: "wrong code records attempt", challenge: base, submitted: "009999", wantAttempts: 1},
		{name: "expired code is consumed", challenge: expiredPatientChallenge(base, now), submitted: "001234", wantUsedAtPresent: true},
		{name: "used code cannot be replayed", challenge: usedPatientChallenge(base, now), submitted: "001234"},
		{name: "fifth wrong attempt locks challenge", challenge: challengeWithAttempts(base, patientOTPAttemptLimit-1), submitted: "009999", wantAttempts: patientOTPAttemptLimit, wantUsedAtPresent: true},
		{name: "locked challenge stays unusable", challenge: challengeWithAttempts(base, patientOTPAttemptLimit), submitted: "001234", wantAttempts: patientOTPAttemptLimit, wantUsedAtPresent: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			accepted, attempts, usedAt := evaluatePatientOTP(test.challenge, test.submitted, secret, now)
			if accepted != test.wantAccepted || attempts != test.wantAttempts || (usedAt != nil) != test.wantUsedAtPresent {
				t.Fatalf("evaluatePatientOTP() = (%v, %d, %v), want (%v, %d, usedAt=%v)", accepted, attempts, usedAt, test.wantAccepted, test.wantAttempts, test.wantUsedAtPresent)
			}
		})
	}
}

func TestPatientOTPHashIsBoundToChallengeAndPatient(t *testing.T) {
	hash := patientOTPHash("challenge-a", 42, "001234", "secret")
	if hash == patientOTPHash("challenge-b", 42, "001234", "secret") {
		t.Fatal("OTP hash must be bound to its challenge")
	}
	if hash == patientOTPHash("challenge-a", 43, "001234", "secret") {
		t.Fatal("OTP hash must be bound to its patient")
	}
	if hash == patientOTPHash("challenge-a", 42, "001235", "secret") {
		t.Fatal("OTP hash must be bound to its code")
	}
}

func TestRequestPatientOTPRequiresDemoMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("OTP_DEBUG_MODE", "false")
	request := httptest.NewRequest(http.MethodPost, "/auth/patient/otp", strings.NewReader(`{"phone":"9876543210"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request

	RequestPatientOTP(context)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusServiceUnavailable, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "debug_otp") {
		t.Fatalf("disabled debug mode leaked an OTP: %s", recorder.Body.String())
	}
}

func TestPatientLoginRejectsMalformedOTPBeforeDatabaseLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/auth/patient", strings.NewReader(`{"phone":"9876543210","challenge_id":"challenge","otp":"12x"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request

	PatientLogin(context)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusUnauthorized, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), `"token"`) {
		t.Fatalf("malformed OTP unexpectedly produced a token: %s", recorder.Body.String())
	}
}

func expiredPatientChallenge(challenge models.PatientOTPChallenge, now time.Time) models.PatientOTPChallenge {
	challenge.ExpiresAt = now
	return challenge
}

func usedPatientChallenge(challenge models.PatientOTPChallenge, now time.Time) models.PatientOTPChallenge {
	challenge.UsedAt = &now
	return challenge
}

func challengeWithAttempts(challenge models.PatientOTPChallenge, attempts int) models.PatientOTPChallenge {
	challenge.Attempts = attempts
	return challenge
}
