// Package api exposes the core service as a JSON REST API.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"studyhub/internal/core"
)

type handler func(r *http.Request, actor core.User) (any, error)

// New builds the HTTP handler.
// webDir, when not empty, holds the built frontend served on the same origin.
func New(s *core.Service, webDir string) http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, status int, h handler) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			actor, found, err := s.Authenticate(token)
			if err != nil {
				writeError(w, err)
				return
			}
			if !ok || !found {
				write(w, http.StatusUnauthorized, map[string]string{"error": "missing or invalid token"})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			out, err := h(r, actor)
			if err != nil {
				writeError(w, err)
				return
			}
			write(w, status, out)
		})
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if err := s.Ping(); err != nil {
			write(w, http.StatusServiceUnavailable, map[string]string{"status": "database unavailable"})
			return
		}
		write(w, http.StatusOK, ok)
	})

	handle("GET /me", 200, func(_ *http.Request, a core.User) (any, error) { return a, nil })
	handle("GET /users", 200, func(_ *http.Request, a core.User) (any, error) { return s.Users(a) })
	handle("GET /courses", 200, func(_ *http.Request, a core.User) (any, error) { return s.Courses(a) })
	handle("GET /groups", 200, func(_ *http.Request, a core.User) (any, error) { return s.Groups(a) })
	handle("GET /groups/{id}/members", 200, func(r *http.Request, a core.User) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.Members(a, id)
	})
	handle("GET /groups/{id}/sessions", 200, func(r *http.Request, a core.User) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.Sessions(a, id)
	})
	handle("GET /sessions/{id}/attendance", 200, func(r *http.Request, a core.User) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.Attendance(a, id)
	})

	handle("POST /users", 201, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Name      string    `json:"name"`
			Role      core.Role `json:"role"`
			DiscordID string    `json:"discord_id"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		u, token, err := s.CreateUser(a, in.Name, in.Role, in.DiscordID)
		return map[string]any{"user": u, "token": token}, err
	})
	handle("POST /courses", 201, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Title string `json:"title"`
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return s.CreateCourse(a, in.Title)
	})
	handle("POST /courses/{id}/groups", 201, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Name string `json:"name"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return s.CreateGroup(a, id, in.Name)
	})
	handle("POST /groups/{id}/members", 200, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			UserID int64 `json:"user_id"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return ok, s.AddMember(a, id, in.UserID)
	})
	handle("POST /groups/{id}/assignments", 201, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Title string    `json:"title"`
			DueAt time.Time `json:"due_at"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return s.CreateAssignment(a, id, in.Title, in.DueAt)
	})
	handle("PUT /assignments/{id}/submission", 200, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Content string `json:"content"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return s.Submit(a, id, in.Content)
	})
	handle("POST /submissions/{id}/review", 200, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Version  int               `json:"version"`
			Status   core.ReviewStatus `json:"status"`
			Feedback string            `json:"feedback"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return s.Review(a, id, in.Version, in.Status, in.Feedback)
	})
	handle("GET /groups/{id}/pending", 200, func(r *http.Request, a core.User) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.PendingSubmissions(a, id)
	})
	handle("POST /groups/{id}/sessions", 201, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			Title  string    `json:"title"`
			HeldAt time.Time `json:"held_at"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return s.CreateSession(a, id, in.Title, in.HeldAt)
	})
	handle("POST /sessions/{id}/attendance", 200, func(r *http.Request, a core.User) (any, error) {
		var in struct {
			StudentID int64 `json:"student_id"`
		}
		id, err := idAndBody(r, &in)
		if err != nil {
			return nil, err
		}
		return ok, s.MarkAttendance(a, id, in.StudentID)
	})
	handle("GET /students/{id}/progress", 200, func(r *http.Request, a core.User) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.Progress(a, id)
	})
	handle("GET /me/assignments", 200, func(_ *http.Request, a core.User) (any, error) {
		return s.MyAssignments(a)
	})
	handle("GET /admin/report", 200, func(r *http.Request, a core.User) (any, error) {
		days := 14
		if q := r.URL.Query().Get("inactive_days"); q != "" {
			n, err := strconv.Atoi(q)
			if err != nil || n < 1 || n > 3650 {
				return nil, fmt.Errorf("%w: inactive_days must be 1 to 3650", core.ErrInvalid)
			}
			days = n
		}
		return s.Report(a, time.Duration(days)*24*time.Hour)
	})
	if webDir != "" {
		files := http.FileServer(http.Dir(webDir))
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			files.ServeHTTP(w, r)
		})
	}
	return mux
}

var ok = map[string]string{"status": "ok"}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: bad id", core.ErrInvalid)
	}
	return id, nil
}

func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%w: bad JSON body: %v", core.ErrInvalid, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: body must hold one JSON object", core.ErrInvalid)
	}
	return nil
}

func idAndBody(r *http.Request, v any) (int64, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, err
	}
	return id, decode(r, v)
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status, msg := http.StatusInternalServerError, "internal error"
	for target, code := range map[error]int{
		core.ErrInvalid: 400, core.ErrForbidden: 403, core.ErrNotFound: 404, core.ErrConflict: 409,
	} {
		if errors.Is(err, target) {
			status, msg = code, err.Error()
		}
	}
	if status == http.StatusInternalServerError {
		slog.Error("request failed", "error", err)
	}
	write(w, status, map[string]string{"error": msg})
}
