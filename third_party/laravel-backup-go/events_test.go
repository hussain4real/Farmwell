package backup_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	backup "github.com/spatie/laravel-backup-go"
	laravel "go.laravel.com"
	"go.laravel.com/notificationtest"
)

func TestNotificationsDeliverWebhookAndCanBeSuppressedPerRun(t *testing.T) {
	var payloads []backup.Notice
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var notice backup.Notice
		if err := json.Unmarshal(data, &notice); err != nil {
			t.Errorf("invalid webhook JSON: %v", err)
		}
		payloads = append(payloads, notice)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Notifications.WebhookURL = server.URL
		cfg.Notifications.Channels = map[string][]string{"BackupWasSuccessful": {"webhook"}}
	})
	write(t, filepath.Join(root, "source", "file"), "data")
	client.Command("backup:run --disable-notifications").AssertSuccessful()
	client.Command("backup:run").AssertSuccessful()
	if len(payloads) != 1 || payloads[0].Event != "BackupWasSuccessful" || payloads[0].BackupName != "Final application" {
		t.Fatalf("webhooks = %+v", payloads)
	}
}

func TestCustomNotifiableDeliveryDoesNotDisableEvents(t *testing.T) {
	var delivered, events int
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Notifications.Deliver = func(_ context.Context, notice backup.Notice) error {
			if notice.Event != "BackupWasSuccessful" {
				return errors.New("unexpected notice")
			}
			delivered++
			return nil
		}
	}, laravel.Listen(func(context.Context, backup.BackupWasSuccessful) error { events++; return nil }))
	write(t, filepath.Join(root, "source", "file"), "data")
	client.Command("backup:run --disable-notifications").AssertSuccessful()
	client.Command("backup:run").AssertSuccessful()
	if delivered != 1 || events != 2 {
		t.Fatalf("delivered=%d events=%d", delivered, events)
	}
}

func TestFailedWebhookIsReturnedAndNativeNotificationFakeWorks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer server.Close()
	client, root := newApp(t, func(cfg *backup.Config) {
		cfg.Notifications.WebhookURL = server.URL
		cfg.Notifications.Channels = map[string][]string{"BackupWasSuccessful": {"webhook"}}
	})
	write(t, filepath.Join(root, "source", "file"), "data")
	client.Command("backup:run").AssertFailed()
	sent := notificationtest.New(client)
	client.Command("backup:run").AssertSuccessful()
	sent.AssertSent[backup.Notice]()
}

func TestAgeAndStorageBoundariesAndUnreachableDisks(t *testing.T) {
	client, _ := newApp(t, func(cfg *backup.Config) {
		cfg.Monitors = []backup.Monitor{{Name: "app", Disks: []string{"missing"}, Checks: []backup.HealthCheck{backup.HealthCheckFunc(func(context.Context, backup.Destination, []backup.Backup) error {
			t.Error("unreachable disk ran a health check")
			return nil
		})}}}
	})
	ctx := client.Context()
	now := time.Date(2026, 12, 2, 12, 30, 40, 0, time.UTC)
	for _, age := range []time.Duration{24*time.Hour - time.Second, 24 * time.Hour} {
		err := backup.MaximumAge(24*time.Hour).Check(ctx, backup.Destination{}, []backup.Backup{{Date: now.Add(-age)}})
		if (err != nil) != (age == 24*time.Hour) {
			t.Fatalf("age %s = %v", age, err)
		}
	}
	for _, size := range []int64{9, 10, 11} {
		err := backup.MaximumStorage(10).Check(ctx, backup.Destination{}, []backup.Backup{{Size: size}})
		if (err != nil) != (size > 10) {
			t.Fatalf("size %d = %v", size, err)
		}
	}
	statuses, err := backup.From(ctx).Monitor(ctx, "", true)
	if !errors.Is(err, backup.ErrUnhealthy) || len(statuses) != 1 || statuses[0].Reachable || !strings.Contains(statuses[0].Failures[0].Message, "missing") {
		t.Fatalf("statuses = %+v %v", statuses, err)
	}
}
