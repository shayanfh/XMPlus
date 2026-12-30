package xmplus

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/XMPlusDev/XMPlus/api"
)

type trafficTransport func(*http.Request) (*http.Response, error)

func (f trafficTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTrafficReportResponse(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"accepted", http.StatusOK, `{"ret":1}`, false},
		{"bad request", http.StatusBadRequest, `{"error":"invalid report"}`, true},
		{"server error", http.StatusInternalServerError, `{"error":"temporary failure"}`, true},
		{"invalid response", http.StatusOK, "invalid json", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := New(&api.Config{APIHost: "https://panel.example.test", NodeID: 14})
			client.client.SetTransport(trafficTransport(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPost || req.URL.Path != "/api/traffic/14" {
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
				}
				return &http.Response{StatusCode: test.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(test.body)), Request: req}, nil
			}))
			batch := []api.SubscriptionTraffic{{UID: 1, Upload: 73, Download: 22}}
			err := client.ReportSubscriptionTraffic(&batch)
			if (err != nil) != test.wantErr {
				t.Fatalf("HTTP %d: got error %v, want error %t", test.status, err, test.wantErr)
			}
		})
	}
}
