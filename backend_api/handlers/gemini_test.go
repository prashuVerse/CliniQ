package handlers

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PrasadNaik1310/CliniQ/models"
)

func TestBuildGeminiRequestUsesPersistedRecordContents(t *testing.T) {
	dir := t.TempDir()
	txtPath := filepath.Join(dir, "lab.txt")
	pdfPath := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(txtPath, []byte("Hemoglobin: 13 g/dL"), 0o600); err != nil {
		t.Fatal(err)
	}
	pdfBytes := []byte("%PDF-synthetic")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	request, sources, err := buildGeminiRequest([]models.Prescription{
		{FileName: "lab.txt", FilePath: txtPath, FileType: "txt"},
		{FileName: "scan.pdf", FilePath: pdfPath, FileType: "pdf"},
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if request.GenerationConfig.ResponseMIMEType != "application/json" {
		t.Fatalf("response MIME type = %q, want application/json", request.GenerationConfig.ResponseMIMEType)
	}
	if len(sources) != 2 || sources[0] != "lab.txt" || sources[1] != "scan.pdf" {
		t.Fatalf("sources = %#v", sources)
	}
	parts := request.Contents[0].Parts
	if !strings.Contains(parts[0].Text, "Hemoglobin: 13 g/dL") || !strings.Contains(parts[0].Text, "lab.txt") {
		t.Fatalf("text source content missing from Gemini prompt: %q", parts[0].Text)
	}
	if len(parts) != 2 || parts[1].InlineData == nil {
		t.Fatalf("expected one PDF inline part, got %#v", parts)
	}
	if parts[1].InlineData.MIMEType != "application/pdf" {
		t.Fatalf("PDF mime type = %q", parts[1].InlineData.MIMEType)
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[1].InlineData.Data)
	if err != nil || string(decoded) != string(pdfBytes) {
		t.Fatalf("PDF bytes did not round trip: %q, %v", decoded, err)
	}
}

func TestBuildGeminiRequestRejectsMissingFile(t *testing.T) {
	_, _, err := buildGeminiRequest([]models.Prescription{{
		FileName: "missing.txt", FilePath: filepath.Join(t.TempDir(), "missing.txt"), FileType: "txt",
	}}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "could not read") {
		t.Fatalf("expected missing file error, got %v", err)
	}
}

func TestPerformGeminiRequestSendsKeyAndParsesText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "test-key" {
			t.Errorf("Gemini API key query parameter missing")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Summary from source."}]}}]}`))
	}))
	defer server.Close()

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, err := performGeminiRequest(server.Client(), target, "test-key", geminiRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Summary from source." {
		t.Fatalf("analysis = %q", got)
	}
}

func TestParseGeminiAnalysisBuildsTimelineAndValidatesSources(t *testing.T) {
	date := "2025-02-14"
	analysis, err := parseGeminiAnalysis(`{"overview":"The sources document a visit and a lab report.","events":[{"date":"2025-02-14","title":"Outpatient visit","type":"visit","summary":"A routine follow-up is documented.","sources":["visit.txt"]},{"date":null,"title":"Lab report","type":"lab","summary":"A basic metabolic panel is included.","sources":["lab.pdf"]}]}`, []string{"visit.txt", "lab.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if analysis.Overview == "" || len(analysis.Events) != 2 {
		t.Fatalf("parsed analysis = %#v", analysis)
	}
	if analysis.Events[0].Date == nil || *analysis.Events[0].Date != date {
		t.Fatalf("event date = %#v", analysis.Events[0].Date)
	}
	if analysis.Events[1].Date != nil || analysis.Events[1].Sources[0] != "lab.pdf" {
		t.Fatalf("undated event = %#v", analysis.Events[1])
	}
}

func TestParseGeminiAnalysisRejectsUnknownSource(t *testing.T) {
	_, err := parseGeminiAnalysis(`{"overview":"Summary.","events":[{"date":null,"title":"Visit","type":"visit","summary":"A visit is documented.","sources":["invented.pdf"]}]}`, []string{"actual.pdf"})
	if err == nil || !strings.Contains(err.Error(), "unknown source") {
		t.Fatalf("expected unknown-source error, got %v", err)
	}
}

func TestCallGeminiWithFallbackAfterServiceUnavailable(t *testing.T) {
	var models []string
	got, err := callGeminiWithFallback("primary-model", "fallback-model", func(model string) (string, error) {
		models = append(models, model)
		if model == "primary-model" {
			return "", &geminiStatusError{statusCode: http.StatusServiceUnavailable}
		}
		return "Fallback summary", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Fallback summary" {
		t.Fatalf("analysis = %q", got)
	}
	if len(models) != 2 || models[0] != "primary-model" || models[1] != "fallback-model" {
		t.Fatalf("models called = %#v", models)
	}
}

func TestCallGeminiWithFallbackDoesNotFallbackOnOtherErrors(t *testing.T) {
	calls := 0
	_, err := callGeminiWithFallback("primary-model", "fallback-model", func(string) (string, error) {
		calls++
		return "", &geminiStatusError{statusCode: http.StatusTooManyRequests}
	})
	if err == nil {
		t.Fatal("expected primary-model error")
	}
	if calls != 1 {
		t.Fatalf("model calls = %d, want 1", calls)
	}
}
