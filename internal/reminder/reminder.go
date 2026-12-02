// Package reminder sends deadline reminders in the background.
package reminder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"studyhub/internal/core"
)

type Notifier interface {
	Notify(ctx context.Context, message string) error
}

// Discord posts to a channel webhook.
type Discord struct {
	WebhookURL string
	Client     *http.Client
}

func (d Discord) Notify(ctx context.Context, message string) error {
	body, err := json.Marshal(map[string]any{
		"content": message,
		// Assignment titles are user input: never let them ping @everyone.
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid webhook URL") // the URL is a secret: do not echo it
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL from the message
		}
		return fmt.Errorf("discord request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("discord returned %s", res.Status)
	}
	return nil
}

// Once sends every due reminder. Failed ones are retried on the next call.
func Once(ctx context.Context, s *core.Service, n Notifier, window time.Duration) {
	due, err := s.ClaimReminders(window)
	if err != nil {
		slog.Warn("claim reminders", "error", err)
		return
	}
	for _, a := range due {
		msg := fmt.Sprintf("Reminder: %q (group %d) is due %s", a.Title, a.GroupID,
			a.DueAt.UTC().Format("2006-01-02 15:04 UTC"))
		if err := n.Notify(ctx, msg); err != nil {
			if rerr := s.ReleaseReminder(a.ID); rerr != nil {
				slog.Error("release reminder", "assignment", a.ID, "error", rerr)
			}
			slog.Warn("reminder failed", "assignment", a.ID, "error", err)
		}
	}
}

// Run calls Once every interval until ctx is cancelled.
func Run(ctx context.Context, s *core.Service, n Notifier, interval, window time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		Once(ctx, s, n, window)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
