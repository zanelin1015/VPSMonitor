package networktest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestJSONIncludesGlobalpingValidationDetail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"type":"validation_error","message":"Parameter validation failed.","params":{"measurementOptions.ipVersion":"Not allowed for an IP target"}}}`)
	}))
	defer server.Close()

	err := RequestJSON(context.Background(), server.Client(), http.MethodPost, server.URL, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") || !strings.Contains(err.Error(), "measurementOptions.ipVersion: Not allowed for an IP target") {
		t.Fatalf("missing Globalping validation detail: %v", err)
	}
}
