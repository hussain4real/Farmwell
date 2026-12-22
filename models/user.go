package models

import (
	"context"
	"strconv"
	"time"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// User represents an authenticated Farmwell account.
type User struct {
	model.Model

	ID                       int64                    `json:"id"`
	Name                     string                   `json:"name"`
	Email                    *string                  `json:"email"`
	Phone                    *string                  `json:"-"`
	EmailVerifiedAt          *time.Time               `json:"email_verified_at"`
	PhoneVerifiedAt          *time.Time               `json:"phone_verified_at"`
	Password                 string                   `json:"-"`
	CurrentTeamID            *int64                   `json:"current_team_id"`
	PlatformRole             *string                  `json:"platform_role"`
	TwoFactorSecret          *string                  `json:"-"`
	TwoFactorRecoveryCodes   *string                  `json:"-"`
	TwoFactorConfirmedAt     *time.Time               `json:"two_factor_confirmed_at"`
	FinanceEmailEnabled      *bool                    `json:"finance_email_enabled" db:",default"`
	OperationsEmailEnabled   *bool                    `json:"operations_email_enabled" db:",default"`
	NotificationPreferences  *db.JSON[map[string]any] `json:"notification_preferences"`
	NotificationsPausedUntil *time.Time               `json:"notifications_paused_until"`
	NotificationTimezone     *string                  `json:"notification_timezone"`
	RememberToken            *string                  `json:"-"`
	CreatedAt                time.Time                `json:"created_at"`
	UpdatedAt                time.Time                `json:"updated_at"`

	CurrentTeam               *Team                      `json:"current_team,omitzero" model:"belongs_to,foreign_key=current_team_id"`
	Teams                     []Team                     `json:"teams,omitzero" model:"belongs_to_many,table=team_members,parent_column=user_id,related_column=team_id"`
	TeamMemberships           []Membership               `json:"team_memberships,omitzero" model:"has_many,foreign_key=user_id"`
	Passkeys                  []Passkey                  `json:"passkeys,omitzero" model:"has_many"`
	Roles                     []permission.Role          `json:"roles,omitzero" model:"morph_to_many,name=model,table=model_has_roles,related_column=role_id"`
	Permissions               []permission.Permission    `json:"permissions,omitzero" model:"morph_to_many,name=model,table=model_has_permissions,related_column=permission_id"`
	InvestorAgreements        []InvestorAgreement        `json:"investor_agreements,omitzero" model:"has_many,foreign_key=investor_id"`
	DecidedApprovalRequests   []ApprovalRequest          `json:"decided_approval_requests,omitzero" model:"has_many,foreign_key=decided_by_id"`
	RecordedHarvests          []HarvestRecord            `json:"recorded_harvests,omitzero" model:"has_many,foreign_key=recorded_by_id"`
	RecordedSales             []SaleRecord               `json:"recorded_sales,omitzero" model:"has_many,foreign_key=recorded_by_id"`
	WhatsappAssistantSessions []WhatsappAssistantSession `json:"whatsapp_assistant_sessions,omitzero" model:"has_many"`
	PushSubscriptions         []PushSubscription         `json:"push_subscriptions,omitzero" model:"has_many"`
	WorkspaceNotifications    []WorkspaceNotification    `json:"workspace_notifications,omitzero" model:"has_many"`
}

var (
	_ auth.Authenticatable = User{}
	_ auth.MustVerifyEmail = User{}
)

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) HasVerifiedEmail() bool {
	return u.EmailVerifiedAt != nil
}

func (u User) EmailForVerification() string {
	if u.Email == nil {
		return ""
	}

	return *u.Email
}

func (User) PermissionGuard() string {
	return "web"
}

func (User) PreferredLocale() string {
	return "en"
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
