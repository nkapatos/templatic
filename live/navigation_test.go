package live

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageReportKeepsSessionAndOrdersItsSwaps(t *testing.T) {
	w := NewWorld()
	s := newTestSession(t, w, "nav")
	before := w.swapGen.Add(1)
	report := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(commandRequest{SID: "nav", Page: path})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(string(data)))
		res := httptest.NewRecorder()
		w.Commands().ServeHTTP(res, req)
		return res
	}
	res := report("/orders?status=paid")
	var got struct {
		Floor uint64 `json:"swapFloor"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK || got.Floor != before {
		t.Fatalf("page report: status %d, body %s, error %v", res.Code, res.Body, err)
	}
	address := s.URL()
	if address.RequestURI() != "/orders?status=paid" {
		t.Fatalf("the existing session still reports %q", address.RequestURI())
	}
	if bad := report("//example.net/orders"); bad.Code != http.StatusBadRequest {
		t.Fatalf("nonlocal address was accepted: %d", bad.Code)
	}
	if gotURL := s.URL(); gotURL.RequestURI() != address.RequestURI() {
		t.Fatalf("refused report changed the session address to %q", gotURL.RequestURI())
	}
}
