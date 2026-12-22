---
title: Adding extra notification channels
weight: 2
---

By default the package can send notifications via email, Slack, Discord or a webhook. You can also add an extra notification channel.

In the following example we're going to add a channel that sends JSON to your own alert service. Other notification drivers can be added in the same way.

### 1. Install the notification channel driver

Register the driver through `laravel.Options.NotificationChannels`. If the driver is provided by a package, follow its installation instructions.

For your own alert service, you can define a channel with Laravel's HTTP client:

```go
type AlertRecipient struct {
    URL string
}

func (r AlertRecipient) AlertURL() string { return r.URL }

type AlertMessage struct {
    Text string `json:"text"`
}

var AlertChannel = notification.NewChannel("app.backup-alert", AlertRecipient.AlertURL,
    func(ctx context.Context, url string, message AlertMessage) error {
        _, err := httpclient.JSON(message).EnsureSuccessful().Post(ctx, url)
        return err
    },
)
```

Import `"context"`, `"go.laravel.com/httpclient"` and `"go.laravel.com/notification"`. Add `AlertChannel` to `laravel.Options.NotificationChannels`:

```go
NotificationChannels: []notification.Channel{AlertChannel},
```

### 2. Creating your own custom notification

Let's say you want to be notified via this channel when a backup fails. Create your own notification type. Unlike the PHP package, there is no base notification class to extend:

```go
type BackupHasFailedNotification struct {
    Notice backup.Notice
}

func (n BackupHasFailedNotification) Messages(r AlertRecipient) (notification.Messages, error) {
    return notification.Messages{
        Channels: []any{AlertMessage{Text: n.Notice.Message}},
    }, nil
}
```

Import `backup "github.com/spatie/laravel-backup-go"` as well.

### 3. Register your custom notification in the configuration

Set `Config.Notifications.Deliver` to construct your notification and choose its recipient:

```go
cfg.Notifications.Deliver = func(ctx context.Context, notice backup.Notice) error {
    if notice.Event != "BackupHasFailed" {
        return nil
    }
    return notification.Send(ctx, BackupHasFailedNotification{Notice: notice},
        AlertRecipient{URL: "https://alerts.example.com/backups"})
}
```

This callback replaces the built-in notifications for all events. Add any other events and channels you want to receive here too.
