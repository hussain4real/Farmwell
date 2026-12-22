---
title: Customizing the notifiable
weight: 3
---

Laravel's notifications are sent to a notifiable. A notifiable provides configuration values that determine how notifications will be sent.

By default the package uses `notification.Routes` from the configured mail, Slack, Discord and webhook destinations. All mail notifications will be sent to the address specified in `Config.Notifications.MailTo`.

If you use a channel that needs extra information from the notifiable, you can supply your own type. Go uses methods such as `MailAddress` or `SlackRoute` instead of extending a default notifiable class.

Here's how a custom mail recipient and notification might look. Import `backup "github.com/spatie/laravel-backup-go"`, `"go.laravel.com/mail"` and `"go.laravel.com/notification"`:

```go
type BackupNotifiable struct {
    Email string
}

func (n BackupNotifiable) MailAddress() mail.Address {
    return mail.Addr(n.Email)
}

type BackupNotification struct {
    Notice backup.Notice
}

func (n BackupNotification) Messages(recipient BackupNotifiable) (notification.Messages, error) {
    return notification.Messages{
        Mail: mail.Message{Subject: n.Notice.Event, Text: n.Notice.Message},
    }, nil
}
```

Don't forget to register the notification and its recipient in the package's configuration callback. Import `"context"` for the callback:

```go
cfg.Notifications.Deliver = func(ctx context.Context, notice backup.Notice) error {
    return notification.Send(ctx, BackupNotification{Notice: notice},
        BackupNotifiable{Email: "ops@example.com"})
}
```
