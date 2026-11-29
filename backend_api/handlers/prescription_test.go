package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PrasadNaik1310/CliniQ/db"
	"github.com/PrasadNaik1310/CliniQ/models"
	"github.com/PrasadNaik1310/CliniQ/storage"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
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

type memoryObjectStore struct {
	content string
}

func (s memoryObjectStore) Put(context.Context, string, io.Reader, int64, string) error { return nil }
func (s memoryObjectStore) Get(context.Context, string) (storage.Object, error) {
	return storage.Object{Body: io.NopCloser(strings.NewReader(s.content)), Size: int64(len(s.content)), ContentType: "text/plain"}, nil
}
func (s memoryObjectStore) Delete(context.Context, string) error { return nil }

func TestReadPrescriptionContentsUsesObjectStoreForRemoteRecords(t *testing.T) {
	record := models.Prescription{StorageProvider: "s3", FilePath: "prescriptions/42/record.txt"}
	contents, err := readPrescriptionContents(context.Background(), record, t.TempDir(), memoryObjectStore{content: "stored record"})
	if err != nil || string(contents) != "stored record" {
		t.Fatalf("readPrescriptionContents() = (%q, %v)", contents, err)
	}
}

func TestReadPrescriptionContentsRejectsRemoteRecordWithoutStore(t *testing.T) {
	_, err := readPrescriptionContents(context.Background(), models.Prescription{StorageProvider: "s3", FilePath: "record.txt"}, t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "object storage is unavailable") {
		t.Fatalf("expected missing object storage error, got %v", err)
	}
}

type accessTrackingObjectStore struct {
	getCalls    int
	deleteCalls int
}

func (s *accessTrackingObjectStore) Put(context.Context, string, io.Reader, int64, string) error {
	return nil
}
func (s *accessTrackingObjectStore) Get(context.Context, string) (storage.Object, error) {
	s.getCalls++
	return storage.Object{Body: io.NopCloser(strings.NewReader("private record")), Size: 14}, nil
}
func (s *accessTrackingObjectStore) Delete(context.Context, string) error {
	s.deleteCalls++
	return nil
}

func TestPatientCannotDownloadOrDeleteAnotherPatientsRecord(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, testCase := range []struct {
		name    string
		method  string
		handler gin.HandlerFunc
	}{
		{name: "download", method: http.MethodGet, handler: DownloadPrescription},
		{name: "delete", method: http.MethodDelete, handler: DeletePrescription},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
				DisableAutomaticPing: true,
				Logger:               logger.Default.LogMode(logger.Silent),
			})
			if err != nil {
				t.Fatal(err)
			}
			previousDB := db.DB
			db.DB = gormDB
			t.Cleanup(func() { db.DB = previousDB })

			mock.ExpectQuery(`SELECT .*FROM "prescriptions" WHERE \(id = \$1 AND user_id = \$2\).*`).
				WithArgs("55", int64(9), int64(1)).
				WillReturnRows(sqlmock.NewRows([]string{"id"}))

			store := &accessTrackingObjectStore{}
			router := gin.New()
			router.Handle(testCase.method, "/prescriptions/:id", func(c *gin.Context) {
				c.Set("user_id", "9")
				c.Request = c.Request.WithContext(storage.WithObjectStore(c.Request.Context(), store))
				testCase.handler(c)
			})
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(testCase.method, "/prescriptions/55", nil)
			router.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d; response: %s", recorder.Code, http.StatusNotFound, recorder.Body.String())
			}
			if store.getCalls != 0 || store.deleteCalls != 0 {
				t.Fatalf("object store calls = get %d, delete %d; want no access", store.getCalls, store.deleteCalls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
