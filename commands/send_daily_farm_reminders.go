package commands

import (
	"context"
	"database/sql"
	"errors"
	"flag"

	"go.laravel.com/console"
	"go.laravel.com/model"

	notifact "app/actions/notifications"
	"app/enums"
	"app/models"
)

// SendDailyFarmReminders queues daily operational reminder digests for active farm teams.
type SendDailyFarmReminders struct {
	teamSlug string
}

func (*SendDailyFarmReminders) Name() string { return "farmwell:send-daily-reminders" }
func (*SendDailyFarmReminders) Description() string {
	return "Send daily operational reminders and health, stock, and water alerts to active farm teams"
}

func (cmd *SendDailyFarmReminders) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.teamSlug, "team", "", "Limit reminders to a specific team slug")
}

func (cmd *SendDailyFarmReminders) Run(ctx context.Context, c *console.Console) error {
	teams, err := notifact.ReceivingNotificationTeams(ctx, cmd.teamSlug)
	if err != nil {
		return err
	}

	notificationsSent := 0
	for _, team := range teams {
		setting, err := model.Query[models.TeamSetting]().
			WhereEq("team_id", team.ID).
			WhereEq("setting_group", "operations").
			WhereEq("setting_key", "daily_reminders").
			First(ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			if enabled, ok := setting.Value.V["enabled"].(bool); ok && !enabled {
				continue
			}
		}

		digest, err := notifact.BuildDailyReminders(ctx, team)
		if err != nil {
			return err
		}
		if !digest.HasAlerts {
			continue
		}

		memberships, err := model.Query[models.Membership]().
			WhereEq("team_id", team.ID).
			WhereIn("role", []string{
				enums.TeamRoleOwner.String(),
				enums.TeamRoleAdmin.String(),
				enums.TeamRoleOperator.String(),
			}).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return err
		}
		if len(memberships) == 0 {
			continue
		}

		userIDs := make([]int64, 0, len(memberships))
		for _, m := range memberships {
			userIDs = append(userIDs, m.UserID)
		}

		recipients, err := model.Query[models.User]().
			WhereIn("id", userIDs).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return err
		}

		eventKey := "operations.digest:" + itoa(team.ID) + ":" + digest.Date
		digestMap := digest.ToMap()
		for _, recipient := range recipients {
			if _, err := notifact.QueueWorkspaceNotification(
				ctx,
				team,
				recipient,
				"operations.digest",
				eventKey,
				team.ID,
				digestMap,
			); err != nil {
				return err
			}
			notificationsSent++
		}
	}

	c.Successf("Processed %d daily farm reminder recipient(s).", notificationsSent)
	return nil
}

func itoa(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
