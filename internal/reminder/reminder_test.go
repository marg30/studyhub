package reminder

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studyhub/internal/core"
	"studyhub/internal/testdb"
)

func TestReminderRetriesThenSendsOnce(t *testing.T) {
	var calls int
	var last string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		last = string(b)
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	s, err := core.Open(testdb.DSN(t), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	const token = "test-admin-token-0123456789"
	if err := s.Bootstrap(token); err != nil {
		t.Fatal(err)
	}
	admin, _, _ := s.Authenticate(token)
	c, _ := s.CreateCourse(admin, "Korean 1")
	g, _ := s.CreateGroup(admin, c.ID, "A")
	if _, err := s.CreateAssignment(admin, g.ID, "@everyone", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	d := Discord{WebhookURL: srv.URL, Client: srv.Client()}
	for range 3 {
		Once(context.Background(), s, d, 24*time.Hour)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (one failure, one success)", calls)
	}
	if !strings.Contains(last, `"allowed_mentions":{"parse":[]}`) {
		t.Errorf("mentions not disabled: %s", last)
	}
}
