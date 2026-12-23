package backup

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"

	"go.laravel.com/event"
	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/slack"
)

type DumpingDatabase struct{ Database *Database }
type BackupManifestWasCreated struct{ Manifest *Manifest }
type BackupZipWasCreated struct{ Path string }
type BackupWasSuccessful struct {
	DiskName   string
	BackupName string
}
type BackupHasFailed struct {
	Err        error
	DiskName   string
	BackupName string
}
type CleanupWasSuccessful struct {
	DiskName   string
	BackupName string
}
type CleanupHasFailed struct {
	Err        error
	DiskName   string
	BackupName string
}
type HealthyBackupWasFound struct {
	DiskName   string
	BackupName string
}
type UnhealthyBackupWasFound struct {
	DiskName   string
	BackupName string
	Failures   []Failure
}

// NotificationConfig uses Laravel's notifier. Deliver replaces notification
// construction, routing and delivery together for custom notifiable types.
type NotificationConfig struct {
	MailTo           string
	MailFrom         mail.Address
	Slack            slack.Route
	DiscordURL       string
	DiscordUsername  string
	DiscordAvatarURL string
	WebhookURL       string
	// Channels maps event names to mail, slack, discord and webhook. Nil uses mail.
	Channels map[string][]string
	Deliver  func(context.Context, Notice) error
}

type Notice struct {
	Event            string    `json:"event"`
	BackupName       string    `json:"backup_name"`
	DiskName         string    `json:"disk_name"`
	Message          string    `json:"message"`
	Failures         []Failure `json:"failures,omitempty"`
	channels         []string
	from             mail.Address
	discordUsername  string
	discordAvatarURL string
}

func (n Notice) Messages(_ context.Context, _ notification.Routes) (notification.Messages, error) {
	messages := notification.Messages{}
	for _, channel := range n.channels {
		switch channel {
		case "mail":
			messages.Mail = mail.Message{From: n.from, Subject: n.Event + ": " + n.BackupName, Text: n.Message}
		case "slack":
			messages.Channels = append(messages.Channels, slack.Message{Text: slack.Markdown(n.Message)})
		case "discord":
			messages.Channels = append(messages.Channels, DiscordMessage{Content: n.Message, Username: n.discordUsername, AvatarURL: n.discordAvatarURL})
		case "webhook":
			data, err := json.Marshal(n)
			if err != nil {
				return messages, err
			}
			messages.Channels = append(messages.Channels, WebhookMessage{Payload: data})
		default:
			return messages, fmt.Errorf("%w: unknown notification channel %q", ErrInvalidConfig, channel)
		}
	}
	return messages, nil
}

type WebhookMessage struct {
	Payload jsontext.Value `json:"payload"`
}
type DiscordMessage struct {
	Content   string `json:"content"`
	Username  string `json:"username,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

func (m DiscordMessage) Validate() error {
	if len([]rune(m.Content)) > 2000 {
		return errors.New("backup: Discord message exceeds 2000 characters")
	}
	return nil
}

type WebhookNotifiable interface{ BackupWebhookURL() string }
type DiscordNotifiable interface{ DiscordWebhookURL() string }

var WebhookChannel = notification.NewChannel("spatie.backup.webhook", WebhookNotifiable.BackupWebhookURL, func(ctx context.Context, url string, message WebhookMessage) error {
	_, err := httpclient.JSON(message.Payload).EnsureSuccessful().Post(ctx, url)
	return err
})

var DiscordChannel = notification.NewChannel("spatie.backup.discord", DiscordNotifiable.DiscordWebhookURL, func(ctx context.Context, url string, message DiscordMessage) error {
	_, err := httpclient.JSON(message).EnsureSuccessful().Post(ctx, url)
	return err
})

func (s *Service) emit(ctx context.Context, value any, quiet bool) error {
	if err := event.Dispatch(ctx, value); err != nil {
		return err
	}
	var notice Notice
	switch e := value.(type) {
	case BackupWasSuccessful:
		notice = Notice{Event: "BackupWasSuccessful", BackupName: e.BackupName, DiskName: e.DiskName, Message: "Backup completed successfully"}
	case BackupHasFailed:
		notice = Notice{Event: "BackupHasFailed", BackupName: e.BackupName, DiskName: e.DiskName, Message: e.Err.Error()}
	case CleanupWasSuccessful:
		notice = Notice{Event: "CleanupWasSuccessful", BackupName: e.BackupName, DiskName: e.DiskName, Message: "Cleanup completed successfully"}
	case CleanupHasFailed:
		notice = Notice{Event: "CleanupHasFailed", BackupName: e.BackupName, DiskName: e.DiskName, Message: e.Err.Error()}
	case HealthyBackupWasFound:
		notice = Notice{Event: "HealthyBackupWasFound", BackupName: e.BackupName, DiskName: e.DiskName, Message: "Backups are healthy"}
	case UnhealthyBackupWasFound:
		notice = Notice{Event: "UnhealthyBackupWasFound", BackupName: e.BackupName, DiskName: e.DiskName, Message: "Backups are unhealthy", Failures: e.Failures}
	default:
		return nil
	}
	logger := s.config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.InfoContext(ctx, notice.Event, "backup", notice.BackupName, "disk", notice.DiskName)
	if quiet {
		return nil
	}
	cfg := s.config.Notifications
	if cfg.Deliver != nil {
		return cfg.Deliver(ctx, notice)
	}
	notice.channels = []string{"mail"}
	if cfg.Channels != nil {
		notice.channels = cfg.Channels[notice.Event]
	}
	notice.from = cfg.MailFrom
	notice.discordUsername = cfg.DiscordUsername
	notice.discordAvatarURL = cfg.DiscordAvatarURL
	return notification.Send(ctx, notice, notification.Routes{
		"mail": mail.Addr(cfg.MailTo), "slack": cfg.Slack,
		"spatie.backup.webhook": cfg.WebhookURL, "spatie.backup.discord": cfg.DiscordURL,
	})
}
