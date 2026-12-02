package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studyhub/internal/core"
	"studyhub/internal/testdb"
)

func TestStatusCodes(t *testing.T) {
	const token = "test-admin-token-0123456789"
	s, err := core.Open(testdb.DSN(t), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Bootstrap(token); err != nil {
		t.Fatal(err)
	}
	h := New(s, "")
	for _, c := range []struct {
		method, path, token, body string
		want                      int
	}{
		{"GET", "/healthz", "", "", 200},
		{"GET", "/admin/report", "", "", 401},
		{"GET", "/admin/report", "wrong", "", 401},
		{"GET", "/admin/report", token, "", 200},
		{"GET", "/me", token, "", 200},
		{"GET", "/groups", token, "", 200},
		{"GET", "/admin/report?inactive_days=-1", token, "", 400},
		{"POST", "/courses", token, `{"title":"Korean"}`, 201},
		{"POST", "/courses", token, `{"title":" "}`, 400},
		{"POST", "/courses", token, `{"title":"a"}{}`, 400},
		{"POST", "/courses", token, `{"titel":"a"}`, 400},
		{"POST", "/courses/999/groups", token, `{"name":"A"}`, 404},
		{"PUT", "/assignments/abc/submission", token, `{"content":"x"}`, 400},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s %s = %d, want %d (%s)", c.method, c.path, c.body, w.Code, c.want, w.Body)
		}
	}
}
