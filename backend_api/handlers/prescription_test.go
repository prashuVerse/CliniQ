package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/gin-gonic/gin"
)

func TestPrescriptionResponseOmitsStorageDetails(t *testing.T) {
	record := models.Prescription{
		FileName: "report.pdf",
		FilePath: "/private/storage/secret.pdf",
		FileType: "pdf",
		FileSize: 10,
	}
	encoded, err := json.Marshal(toPrescriptionResponse(record))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private/storage") || strings.Contains(string(encoded), "file_path") {
		t.Fatalf("prescription response exposed storage details: %s", encoded)
	}
}

func TestAuthenticatedPatientID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name string
		id   string
		want uint
		ok   bool
	}{
		{name: "authenticated ID", id: "27", want: 27, ok: true},
		{name: "missing ID", id: "", ok: false},
		{name: "invalid ID", id: "PAT-27", ok: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Set("user_id", tt.id)
			got, ok := authenticatedPatientID(ctx)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("authenticatedPatientID() = (%d, %v), want (%d, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestPrescriptionUploadDirUsesRelativeUploadsDirectory(t *testing.T) {
	t.Setenv("PRESCRIPTION_UPLOAD_DIR", "/var/data/uploads")
	if got := prescriptionUploadDir(); got != "./uploads" {
		t.Fatalf("prescriptionUploadDir() = %q, want %q", got, "./uploads")
	}
}
