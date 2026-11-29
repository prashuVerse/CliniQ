package s3store

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func clearStorageEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"OBJECT_STORAGE_BUCKET",
		"OBJECT_STORAGE_REGION",
		"OBJECT_STORAGE_ENDPOINT",
		"OBJECT_STORAGE_ACCESS_KEY_ID",
		"OBJECT_STORAGE_SECRET_ACCESS_KEY",
		"OBJECT_STORAGE_USE_PATH_STYLE",
	} {
		t.Setenv(key, "")
	}
}

func TestConfigFromEnvDisabledWhenUnset(t *testing.T) {
	clearStorageEnvironment(t)
	_, enabled, err := ConfigFromEnv()
	if err != nil || enabled {
		t.Fatalf("ConfigFromEnv() = (_, %v, %v), want disabled without error", enabled, err)
	}
}

func TestConfigFromEnvRequiresBucketAndRegion(t *testing.T) {
	clearStorageEnvironment(t)
	t.Setenv("OBJECT_STORAGE_BUCKET", "cliniq-test-bucket")
	if _, enabled, err := ConfigFromEnv(); err == nil || !enabled {
		t.Fatalf("ConfigFromEnv() = (_, %v, %v), want enabled configuration error", enabled, err)
	}

	t.Setenv("OBJECT_STORAGE_REGION", "us-east-1")
	cfg, enabled, err := ConfigFromEnv()
	if err != nil || !enabled || cfg.Bucket != "cliniq-test-bucket" || cfg.Region != "us-east-1" {
		t.Fatalf("ConfigFromEnv() = (%+v, %v, %v)", cfg, enabled, err)
	}
}

func TestConfigFromEnvValidatesCredentialsAndPathStyle(t *testing.T) {
	clearStorageEnvironment(t)
	t.Setenv("OBJECT_STORAGE_BUCKET", "cliniq-test-bucket")
	t.Setenv("OBJECT_STORAGE_REGION", "auto")
	t.Setenv("OBJECT_STORAGE_ACCESS_KEY_ID", "test-access-key")
	if _, _, err := ConfigFromEnv(); err == nil {
		t.Fatal("expected error when only one credential is set")
	}
	t.Setenv("OBJECT_STORAGE_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("OBJECT_STORAGE_ENDPOINT", "https://objects.example.test")
	t.Setenv("OBJECT_STORAGE_USE_PATH_STYLE", "true")
	cfg, enabled, err := ConfigFromEnv()
	if err != nil || !enabled || !cfg.UsePathStyle || cfg.Endpoint != "https://objects.example.test" {
		t.Fatalf("ConfigFromEnv() = (%+v, %v, %v)", cfg, enabled, err)
	}
}

func TestS3StorePutGetDelete(t *testing.T) {
	clearStorageEnvironment(t)
	var operations []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cliniq-test-bucket/prescriptions/42/record.txt" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		operations = append(operations, r.Method)
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "stored record" {
				t.Errorf("PUT body = %q, %v", body, err)
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Length", "13")
			_, _ = io.WriteString(w, "stored record")
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request method %q", r.Method)
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	t.Setenv("OBJECT_STORAGE_BUCKET", "cliniq-test-bucket")
	t.Setenv("OBJECT_STORAGE_REGION", "us-east-1")
	t.Setenv("OBJECT_STORAGE_ENDPOINT", server.URL)
	t.Setenv("OBJECT_STORAGE_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("OBJECT_STORAGE_SECRET_ACCESS_KEY", "test-secret-key")
	t.Setenv("OBJECT_STORAGE_USE_PATH_STYLE", "true")
	store, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	key := "prescriptions/42/record.txt"
	if err := store.(*s3ObjectStore).Put(ctx, key, strings.NewReader("stored record"), 13, "text/plain"); err != nil {
		t.Fatal(err)
	}
	object, err := store.(*s3ObjectStore).Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(object.Body)
	_ = object.Body.Close()
	if err != nil || string(body) != "stored record" || object.ContentType != "text/plain" || object.Size != 13 {
		t.Fatalf("Get() = (body %q, type %q, size %d, err %v)", body, object.ContentType, object.Size, err)
	}
	if err := store.(*s3ObjectStore).Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if strings.Join(operations, ",") != "PUT,GET,DELETE" {
		t.Fatalf("S3 operations = %v", operations)
	}
}
