package teams

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/services"
)

const (
	// WorkspacePlanSettingGroup is the team_settings group storing workspace plan selection.
	WorkspacePlanSettingGroup = "workspace"
	// WorkspacePlanSettingKey is the team_settings key storing workspace plan selection.
	WorkspacePlanSettingKey = "plan"

	// PastDueGracePeriod keeps paid access active briefly while Paystack retries a failed renewal.
	PastDueGracePeriod = 7 * 24 * time.Hour
)

// WorkspaceBillingSummary is the compact billing state shared in Inertia currentTeamFeatures.billing.
type WorkspaceBillingSummary struct {
	Status             string  `json:"status"`
	BasePlan           string  `json:"basePlan"`
	EffectivePlan      string  `json:"effectivePlan"`
	IsTrialing         bool    `json:"isTrialing"`
	TrialDaysRemaining int     `json:"trialDaysRemaining"`
	TrialEndsAt        *string `json:"trialEndsAt"`
	HasUsedTrial       bool    `json:"hasUsedTrial"`
	BillingInterval    *string `json:"billingInterval"`
	CurrentPeriodEnd   *string `json:"currentPeriodEnd"`
	PastDue            bool    `json:"pastDue"`
	StarterAIUsed      int     `json:"starterAiUsed"`
	StarterAILimit     int     `json:"starterAiLimit"`
	CanUseAssistant    bool    `json:"canUseAssistant"`
	PaystackEnabled    bool    `json:"paystackEnabled"`
}

// WorkspaceEntitlement is the single source of truth for a team's active plan, trial, and AI quota.
type WorkspaceEntitlement struct {
	Status                string                        `json:"status"`
	BasePlan              enums.WorkspacePlan           `json:"basePlan"`
	EffectivePlan         enums.WorkspacePlan           `json:"effectivePlan"`
	PlanSummary           enums.WorkspacePlanSummary    `json:"planSummary"`
	IsTrialing            bool                          `json:"isTrialing"`
	TrialPlan             *enums.WorkspacePlan          `json:"trialPlan"`
	TrialDaysRemaining    int                           `json:"trialDaysRemaining"`
	TrialStartedAt        *time.Time                    `json:"trialStartedAt"`
	TrialEndsAt           *time.Time                    `json:"trialEndsAt"`
	HasUsedTrial          bool                          `json:"hasUsedTrial"`
	BillingInterval       *string                       `json:"billingInterval"`
	CurrentPeriodStart    *time.Time                    `json:"currentPeriodStart"`
	CurrentPeriodEnd      *time.Time                    `json:"currentPeriodEnd"`
	CanceledAt            *time.Time                    `json:"canceledAt"`
	PastDue               bool                          `json:"pastDue"`
	StarterAIPromptsUsed  int                           `json:"starterAiUsed"`
	StarterAIPromptsLimit int                           `json:"starterAiLimit"`
	CanUseAssistant       bool                          `json:"canUseAssistant"`
	PaystackEnabled       bool                          `json:"paystackEnabled"`
	Subscription          *models.WorkspaceSubscription `json:"-"`
}

// BillingSummary converts the entitlement into the shared Inertia payload shape.
func (e WorkspaceEntitlement) BillingSummary() WorkspaceBillingSummary {
	return WorkspaceBillingSummary{
		Status:             e.Status,
		BasePlan:           e.BasePlan.String(),
		EffectivePlan:      e.EffectivePlan.String(),
		IsTrialing:         e.IsTrialing,
		TrialDaysRemaining: e.TrialDaysRemaining,
		TrialEndsAt:        formatOptionalUTC(e.TrialEndsAt),
		HasUsedTrial:       e.HasUsedTrial,
		BillingInterval:    e.BillingInterval,
		CurrentPeriodEnd:   formatOptionalUTC(e.CurrentPeriodEnd),
		PastDue:            e.PastDue,
		StarterAIUsed:      e.StarterAIPromptsUsed,
		StarterAILimit:     e.StarterAIPromptsLimit,
		CanUseAssistant:    e.CanUseAssistant,
		PaystackEnabled:    e.PaystackEnabled,
	}
}

// ResolveWorkspaceEntitlement computes the effective plan, trial status, and assistant quota for team.
// Precedence: active paid subscription (active, non_renewing before period end, past_due within 7d grace)
// > active trial (trialing before trial_ends_at) > team_settings workspace.plan fallback (default Investor).
func ResolveWorkspaceEntitlement(ctx context.Context, team *models.Team) (WorkspaceEntitlement, error) {
	starterLimit := services.DefaultStarterAIMonthlyLimit
	paystackEnabled := false
	if svc := services.From(ctx); svc != nil {
		if svc.Billing.StarterAIMonthlyLimit >= 0 {
			starterLimit = svc.Billing.StarterAIMonthlyLimit
		} else {
			starterLimit = 0
		}
		paystackEnabled = svc.Paystack != nil && svc.Paystack.Enabled()
	}

	if team == nil {
		plan := enums.WorkspacePlanInvestor
		return WorkspaceEntitlement{
			Status:                enums.SubscriptionStatusActive.String(),
			BasePlan:              plan,
			EffectivePlan:         plan,
			PlanSummary:           plan.Summary(),
			StarterAIPromptsLimit: starterLimit,
			CanUseAssistant:       true,
			PaystackEnabled:       paystackEnabled,
		}, nil
	}

	now := date.Now(ctx).UTC()
	basePlan, err := resolveBaseWorkspacePlan(ctx, team)
	if err != nil {
		return WorkspaceEntitlement{}, err
	}

	var sub *models.WorkspaceSubscription
	foundSub, err := model.Query[models.WorkspaceSubscription]().
		WhereEq("team_id", team.ID).
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
			return WorkspaceEntitlement{}, err
		}
	} else {
		sub = &foundSub
	}

	ent := WorkspaceEntitlement{
		BasePlan:              basePlan,
		EffectivePlan:         basePlan,
		StarterAIPromptsLimit: starterLimit,
		PaystackEnabled:       paystackEnabled,
		Subscription:          sub,
	}

	if sub != nil {
		ent.TrialStartedAt = sub.TrialStartedAt
		ent.TrialEndsAt = sub.TrialEndsAt
		ent.HasUsedTrial = sub.TrialStartedAt != nil
		ent.BillingInterval = sub.BillingInterval
		ent.CurrentPeriodStart = sub.CurrentPeriodStart
		ent.CurrentPeriodEnd = sub.CurrentPeriodEnd
		ent.CanceledAt = sub.CanceledAt
		if sub.TrialPlan != nil {
			tp := enums.WorkspacePlan(*sub.TrialPlan)
			if tp.Valid() {
				ent.TrialPlan = &tp
			}
		}
	}

	if sub != nil && isActivePaidSubscription(sub, now) {
		paidPlan := enums.WorkspacePlan(sub.Plan)
		if !paidPlan.Valid() {
			paidPlan = basePlan
		}
		ent.EffectivePlan = paidPlan
		ent.Status = sub.Status
		ent.PastDue = sub.Status == enums.SubscriptionStatusPastDue.String()
	} else if sub != nil && sub.Status == enums.SubscriptionStatusTrialing.String() && sub.TrialEndsAt != nil && sub.TrialEndsAt.UTC().After(now) {
		trialPlan := enums.WorkspacePlanInvestor
		if ent.TrialPlan != nil && ent.TrialPlan.Valid() {
			trialPlan = *ent.TrialPlan
		}
		ent.EffectivePlan = trialPlan
		ent.Status = enums.SubscriptionStatusTrialing.String()
		ent.IsTrialing = true
		ent.TrialDaysRemaining = trialDaysRemaining(now, sub.TrialEndsAt.UTC())
	} else {
		ent.EffectivePlan = basePlan
		switch {
		case sub == nil:
			if basePlan == enums.WorkspacePlanStarter {
				ent.Status = "free"
			} else {
				ent.Status = enums.SubscriptionStatusActive.String()
			}
		case sub.Status == enums.SubscriptionStatusCanceled.String():
			ent.Status = enums.SubscriptionStatusCanceled.String()
		case sub.Status == enums.SubscriptionStatusExpired.String(),
			sub.Status == enums.SubscriptionStatusTrialing.String():
			ent.Status = enums.SubscriptionStatusExpired.String()
		case sub.Status == enums.SubscriptionStatusNonRenewing.String():
			ent.EffectivePlan = enums.WorkspacePlanStarter
			ent.Status = enums.SubscriptionStatusExpired.String()
		case sub.Status == enums.SubscriptionStatusPastDue.String():
			ent.EffectivePlan = enums.WorkspacePlanStarter
			ent.Status = enums.SubscriptionStatusExpired.String()
			ent.PastDue = true
		default:
			if basePlan == enums.WorkspacePlanStarter {
				ent.Status = "free"
			} else {
				ent.Status = enums.SubscriptionStatusActive.String()
			}
		}
	}

	ent.PlanSummary = ent.EffectivePlan.Summary()
	if ent.EffectivePlan == enums.WorkspacePlanStarter {
		used, err := countMonthlyStarterAssistantPrompts(ctx, team.ID, now)
		if err != nil {
			return WorkspaceEntitlement{}, err
		}
		ent.StarterAIPromptsUsed = used
		ent.CanUseAssistant = used < starterLimit
	} else {
		ent.CanUseAssistant = true
	}

	return ent, nil
}

// ResolveWorkspacePlan returns the effective active plan for the workspace.
// Workspaces without an explicit setting or active subscription/trial default to Investor / Pilot.
func ResolveWorkspacePlan(ctx context.Context, team *models.Team) (enums.WorkspacePlan, error) {
	ent, err := ResolveWorkspaceEntitlement(ctx, team)
	if err != nil {
		return "", err
	}
	return ent.EffectivePlan, nil
}

// SetWorkspacePlan persists the workspace plan setting for a team.
func SetWorkspacePlan(ctx context.Context, team *models.Team, plan enums.WorkspacePlan, actor *models.User) error {
	var updatedBy any
	if actor != nil {
		updatedBy = actor.ID
	}

	_, _, err := model.UpdateOrCreate[models.TeamSetting](
		ctx,
		db.Values{
			"team_id":       team.ID,
			"setting_group": WorkspacePlanSettingGroup,
			"setting_key":   WorkspacePlanSettingKey,
		},
		db.Values{
			"value":      db.NewJSON(map[string]any{"plan": plan.String()}),
			"updated_by": updatedBy,
		},
	)
	if err != nil {
		return err
	}

	team.Settings = nil
	return nil
}

// StartWorkspaceTrial starts a one-time free trial on the workspace if it has never used one.
// Returns (subscription, true, nil) when started, or (existing, false, nil) if already used or subscribed.
func StartWorkspaceTrial(
	ctx context.Context,
	team *models.Team,
	actor *models.User,
	trialPlan enums.WorkspacePlan,
	trialDays int,
) (*models.WorkspaceSubscription, bool, error) {
	if team == nil {
		return nil, false, errors.New("teams: team is required to start trial")
	}

	if !trialPlan.Valid() || trialPlan == enums.WorkspacePlanStarter {
		trialPlan = enums.WorkspacePlanInvestor
	}
	if trialDays <= 0 {
		trialDays = services.DefaultBillingTrialDays
		if svc := services.From(ctx); svc != nil && svc.Billing.TrialDays > 0 {
			trialDays = svc.Billing.TrialDays
		}
	}

	now := date.Now(ctx).UTC()
	endsAt := now.Add(time.Duration(trialDays) * 24 * time.Hour)

	var result models.WorkspaceSubscription
	started := false

	err := db.Transaction(ctx, func(tx context.Context) error {
		existing, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("team_id", team.ID).
			First(tx)
		hasExisting := true
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				hasExisting = false
			} else {
				return err
			}
		}

		if hasExisting {
			if existing.TrialStartedAt != nil || isActivePaidSubscription(&existing, now) {
				result = existing
				return nil
			}
		}

		trialPlanStr := trialPlan.String()
		var billingEmail *string
		if actor != nil && actor.Email != nil && strings.TrimSpace(*actor.Email) != "" {
			e := strings.TrimSpace(*actor.Email)
			billingEmail = &e
		}

		if hasExisting {
			updates := db.Values{
				"plan":                 trialPlanStr,
				"status":               enums.SubscriptionStatusTrialing.String(),
				"trial_plan":           trialPlanStr,
				"trial_started_at":     now,
				"trial_ends_at":        endsAt,
				"trial_reminders_sent": nil,
				"canceled_at":          nil,
			}
			if existing.BillingEmail == nil && billingEmail != nil {
				updates["billing_email"] = *billingEmail
			}
			if err := model.Update(tx, &existing, updates); err != nil {
				return err
			}
			existing.Plan = trialPlanStr
			existing.Status = enums.SubscriptionStatusTrialing.String()
			existing.TrialPlan = &trialPlanStr
			existing.TrialStartedAt = &now
			existing.TrialEndsAt = &endsAt
			existing.TrialRemindersSent = nil
			existing.CanceledAt = nil
			if existing.BillingEmail == nil && billingEmail != nil {
				existing.BillingEmail = billingEmail
			}
			result = existing
		} else {
			sub := models.WorkspaceSubscription{
				TeamID:         team.ID,
				Plan:           trialPlanStr,
				Status:         enums.SubscriptionStatusTrialing.String(),
				TrialPlan:      &trialPlanStr,
				TrialStartedAt: &now,
				TrialEndsAt:    &endsAt,
				BillingEmail:   billingEmail,
			}
			if err := model.Create(tx, &sub); err != nil {
				return err
			}
			result = sub
		}

		var actorID *int64
		if actor != nil {
			id := actor.ID
			actorID = &id
		}
		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", result.ID)
		_, err = audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     actorID,
			Action:      "billing.trial_started",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"plan":             trialPlanStr,
				"trial_days":       trialDays,
				"trial_started_at": now.Format(time.RFC3339),
				"trial_ends_at":    endsAt.Format(time.RFC3339),
			},
		})
		if err != nil {
			return err
		}

		started = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}

	return &result, started, nil
}

// UsedSeatCount returns the number of active memberships plus unexpired pending invitations.
func UsedSeatCount(ctx context.Context, team *models.Team) (int, error) {
	members, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		Count(ctx)
	if err != nil {
		return 0, err
	}

	now := date.Now(ctx).UTC()
	pending, err := db.Table("team_invitations").
		Where("team_id", "=", team.ID).
		WhereNull("accepted_at").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("expires_at").OrWhere("expires_at", ">", now)
		}).
		Count(ctx)
	if err != nil {
		return 0, err
	}

	return members + pending, nil
}

// CanAddFarm reports whether the team's plan permits creating another non-sample farm.
func CanAddFarm(ctx context.Context, team *models.Team) (bool, error) {
	plan, err := ResolveWorkspacePlan(ctx, team)
	if err != nil {
		return false, err
	}

	limit := plan.MaxFarms()
	if limit == nil {
		return true, nil
	}

	count, err := db.Table("farms").
		Where("team_id", "=", team.ID).
		Where("is_sample", "=", false).
		Count(ctx)
	if err != nil {
		return false, err
	}

	return count < *limit, nil
}

// CanAddMember reports whether the team's plan permits adding or inviting another member.
func CanAddMember(ctx context.Context, team *models.Team) (bool, error) {
	plan, err := ResolveWorkspacePlan(ctx, team)
	if err != nil {
		return false, err
	}

	limit := plan.MaxMembers()
	if limit == nil {
		return true, nil
	}

	used, err := UsedSeatCount(ctx, team)
	if err != nil {
		return false, err
	}

	return used < *limit, nil
}

func resolveBaseWorkspacePlan(ctx context.Context, team *models.Team) (enums.WorkspacePlan, error) {
	var setting *models.TeamSetting
	if len(team.Settings) > 0 {
		for i := range team.Settings {
			item := &team.Settings[i]
			if item.SettingGroup == WorkspacePlanSettingGroup && item.SettingKey == WorkspacePlanSettingKey {
				setting = item
				break
			}
		}
	}

	if setting == nil {
		found, err := model.Query[models.TeamSetting]().
			WhereEq("team_id", team.ID).
			WhereEq("setting_group", WorkspacePlanSettingGroup).
			WhereEq("setting_key", WorkspacePlanSettingKey).
			First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return enums.WorkspacePlanInvestor, nil
			}
			return "", err
		}
		setting = &found
	}

	if raw, ok := setting.Value.V["plan"].(string); ok {
		plan := enums.WorkspacePlan(raw)
		if plan.Valid() {
			return plan, nil
		}
	}

	return enums.WorkspacePlanInvestor, nil
}

func isActivePaidSubscription(sub *models.WorkspaceSubscription, now time.Time) bool {
	if sub == nil {
		return false
	}
	switch enums.SubscriptionStatus(sub.Status) {
	case enums.SubscriptionStatusActive:
		return true
	case enums.SubscriptionStatusNonRenewing:
		return sub.CurrentPeriodEnd != nil && sub.CurrentPeriodEnd.UTC().After(now)
	case enums.SubscriptionStatusPastDue:
		return sub.CurrentPeriodEnd != nil && sub.CurrentPeriodEnd.UTC().Add(PastDueGracePeriod).After(now)
	default:
		return false
	}
}

func countMonthlyStarterAssistantPrompts(ctx context.Context, teamID int64, now time.Time) (int, error) {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return db.Table("ai_usage_events").
		Where("team_id", "=", teamID).
		Where("occurred_at", ">=", monthStart).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereGroup(func(sub *db.Query) *db.Query {
				return sub.WhereIn("feature", []string{
					enums.AiUsageFeatureAssistant.String(),
					enums.AiUsageFeatureWhatsappAssistant.String(),
				}).WhereIn("agent_class", []string{
					"App\\Ai\\Agents\\FarmwellAssistant",
					"farmwell-assistant",
				})
			}).OrWhereGroup(func(sub *db.Query) *db.Query {
				return sub.WhereIn("feature", []string{
					enums.AiUsageFeatureWhatsappVoice.String(),
					enums.AiUsageFeatureWhatsappTranscription.String(),
				}).
					Where("agent_class", "=", enums.WhatsappStandaloneVoiceUsageClass).
					Where("status", "=", "completed")
			})
		}).
		Count(ctx)
}

func trialDaysRemaining(now, endsAt time.Time) int {
	diff := endsAt.Sub(now)
	if diff <= 0 {
		return 0
	}
	days := int(math.Ceil(diff.Hours() / 24))
	if days < 1 {
		return 1
	}
	return days
}

func formatOptionalUTC(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
