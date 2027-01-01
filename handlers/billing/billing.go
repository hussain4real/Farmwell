package billing

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	billingactions "app/actions/billing"
	teamactions "app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

type startTrialForm struct {
	Plan string `json:"plan"`
}

func (f *startTrialForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.In(enums.WorkspacePlanPro.String(), enums.WorkspacePlanInvestor.String())),
	)
}

type checkoutForm struct {
	Plan         string  `json:"plan"`
	Interval     string  `json:"interval"`
	Email        *string `json:"email"`
	BillingEmail *string `json:"billing_email"`
}

func (f *checkoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In(enums.WorkspacePlanPro.String(), enums.WorkspacePlanInvestor.String())),
		rule.Field(&f.Interval, rule.Required, rule.In(enums.BillingIntervalStringValues()...)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.BillingEmail, rule.Email, rule.Max(255)),
	)
}

type billingSubscriptionView struct {
	ID                      int64      `json:"id"`
	Plan                    string     `json:"plan"`
	BillingInterval         *string    `json:"billingInterval"`
	Status                  string     `json:"status"`
	TrialPlan               *string    `json:"trialPlan"`
	TrialStartedAt          *time.Time `json:"trialStartedAt"`
	TrialEndsAt             *time.Time `json:"trialEndsAt"`
	BillingEmail            *string    `json:"billingEmail"`
	CurrentPeriodStart      *time.Time `json:"currentPeriodStart"`
	CurrentPeriodEnd        *time.Time `json:"currentPeriodEnd"`
	CanceledAt              *time.Time `json:"canceledAt"`
	HasPaystackSubscription bool       `json:"hasPaystackSubscription"`
}

type billingTransactionView struct {
	ID                    int64      `json:"id"`
	Reference             string     `json:"reference"`
	Plan                  string     `json:"plan"`
	BillingInterval       string     `json:"billingInterval"`
	AmountMinor           int64      `json:"amountMinor"`
	Currency              string     `json:"currency"`
	Status                string     `json:"status"`
	PaystackTransactionID *string    `json:"paystackTransactionId"`
	PaidAt                *time.Time `json:"paidAt"`
	CreatedAt             time.Time  `json:"createdAt"`
}

// Show renders the workspace billing page with entitlement, pricing catalog, usage, and history.
func Show(r *web.Request) *web.Response {
	user, team, errRes := resolveTeamContext(r)
	if errRes != nil {
		return errRes
	}

	ent, err := teamactions.ResolveWorkspaceEntitlement(r, team)
	if err != nil {
		return web.Fail(err)
	}

	farmCount, err := db.Table("farms").
		Where("team_id", "=", team.ID).
		Where("is_sample", "=", false).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	usedSeats, err := teamactions.UsedSeatCount(r, team)
	if err != nil {
		return web.Fail(err)
	}

	var catalog services.PublicPricingCatalog
	if svc := services.From(r); svc != nil {
		catalog = svc.Billing.PublicCatalog()
	}

	var subView *billingSubscriptionView
	if ent.Subscription != nil {
		s := ent.Subscription
		subView = &billingSubscriptionView{
			ID:                      s.ID,
			Plan:                    s.Plan,
			BillingInterval:         s.BillingInterval,
			Status:                  s.Status,
			TrialPlan:               s.TrialPlan,
			TrialStartedAt:          s.TrialStartedAt,
			TrialEndsAt:             s.TrialEndsAt,
			BillingEmail:            s.BillingEmail,
			CurrentPeriodStart:      s.CurrentPeriodStart,
			CurrentPeriodEnd:        s.CurrentPeriodEnd,
			CanceledAt:              s.CanceledAt,
			HasPaystackSubscription: s.PaystackSubscriptionCode != nil && strings.TrimSpace(*s.PaystackSubscriptionCode) != "",
		}
	}

	txRows, err := model.Query[models.BillingTransaction]().
		WhereEq("team_id", team.ID).
		OrderByDesc("id").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	transactions := make([]billingTransactionView, 0, len(txRows))
	for _, row := range txRows {
		transactions = append(transactions, billingTransactionView{
			ID:                    row.ID,
			Reference:             row.Reference,
			Plan:                  row.Plan,
			BillingInterval:       row.BillingInterval,
			AmountMinor:           row.AmountMinor,
			Currency:              row.Currency,
			Status:                row.Status,
			PaystackTransactionID: row.PaystackTransactionID,
			PaidAt:                row.PaidAt,
			CreatedAt:             row.CreatedAt,
		})
	}

	var defaultBillingEmail *string
	if ent.Subscription != nil && ent.Subscription.BillingEmail != nil && strings.TrimSpace(*ent.Subscription.BillingEmail) != "" {
		e := strings.TrimSpace(*ent.Subscription.BillingEmail)
		defaultBillingEmail = &e
	} else if user.Email != nil && strings.TrimSpace(*user.Email) != "" {
		e := strings.TrimSpace(*user.Email)
		defaultBillingEmail = &e
	}

	canManage, err := canManageBilling(r, user, team)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("billing/Index", inertia.Props{
		"entitlement": ent,
		"pricing":     catalog,
		"usage": map[string]any{
			"farms":          farmCount,
			"maxFarms":       ent.EffectivePlan.MaxFarms(),
			"seats":          usedSeats,
			"maxMembers":     ent.EffectivePlan.MaxMembers(),
			"starterAiUsed":  ent.StarterAIPromptsUsed,
			"starterAiLimit": ent.StarterAIPromptsLimit,
		},
		"subscription":        subView,
		"transactions":        transactions,
		"defaultBillingEmail": defaultBillingEmail,
		"canManageBilling":    canManage,
	})
}

// StartTrial activates the workspace's one-time free trial.
func StartTrial(r *web.Request) *web.Response {
	user, team, errRes := resolveManagedTeamContext(r)
	if errRes != nil {
		return errRes
	}

	var form startTrialForm
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	trialPlan := enums.WorkspacePlanInvestor
	if form.Plan != "" {
		trialPlan = enums.WorkspacePlan(form.Plan)
	}

	_, started, err := teamactions.StartWorkspaceTrial(r, team, user, trialPlan, 0)
	if err != nil {
		return web.Fail(err)
	}

	if started {
		support.SuccessToast("Your free trial is now active.").Flash(r)
	} else {
		support.InfoToast("This workspace has already used its free trial or has an active subscription.").Flash(r)
	}
	return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
}

// Checkout starts a Paystack hosted checkout session and redirects via inertia.Location.
func Checkout(r *web.Request) *web.Response {
	user, team, errRes := resolveManagedTeamContext(r)
	if errRes != nil {
		return errRes
	}

	form, err := r.Validate[checkoutForm]()
	if err != nil {
		return web.Fail(err)
	}

	billingEmail := ""
	if form.BillingEmail != nil && strings.TrimSpace(*form.BillingEmail) != "" {
		billingEmail = strings.TrimSpace(*form.BillingEmail)
	} else if form.Email != nil && strings.TrimSpace(*form.Email) != "" {
		billingEmail = strings.TrimSpace(*form.Email)
	}
	callbackURL := urls.To(r, middleware.TeamPath(team.Slug, "billing/callback"))

	res, err := billingactions.InitializeCheckout(
		r,
		team,
		user,
		enums.WorkspacePlan(form.Plan),
		enums.BillingInterval(form.Interval),
		billingEmail,
		callbackURL,
	)
	if err != nil {
		switch {
		case errors.Is(err, billingactions.ErrBillingUnavailable),
			errors.Is(err, billingactions.ErrInvalidPlanSelection),
			errors.Is(err, billingactions.ErrBillingEmailRequired),
			errors.Is(err, billingactions.ErrPriorSubscriptionSyncPending):
			support.ErrorToast(err.Error()).Flash(r)
			return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
		default:
			return web.Fail(err)
		}
	}

	return inertia.Location(res.AuthorizationURL)
}

// Callback verifies a returning Paystack checkout reference and activates the plan.
func Callback(r *web.Request) *web.Response {
	_, team, errRes := resolveManagedTeamContext(r)
	if errRes != nil {
		return errRes
	}

	ref := strings.TrimSpace(r.URL.Query().Get("reference"))
	if ref == "" {
		ref = strings.TrimSpace(r.URL.Query().Get("trxref"))
	}

	if _, err := billingactions.CompleteCheckoutFromReference(r, team, ref); err != nil {
		switch {
		case errors.Is(err, billingactions.ErrCrossTeamTransaction),
			errors.Is(err, billingactions.ErrPaymentNotCompleted),
			errors.Is(err, billingactions.ErrBillingUnavailable),
			errors.Is(err, billingactions.ErrInvalidPlanSelection):
			support.ErrorToast(err.Error()).Flash(r)
			return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
		default:
			return web.Fail(err)
		}
	}

	support.SuccessToast("Subscription updated successfully.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
}

// ManageLink redirects the workspace admin to Paystack's self-service subscription portal.
func ManageLink(r *web.Request) *web.Response {
	_, team, errRes := resolveManagedTeamContext(r)
	if errRes != nil {
		return errRes
	}

	sub, err := model.Query[models.WorkspaceSubscription]().
		WhereEq("team_id", team.ID).
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			support.ErrorToast(billingactions.ErrNoManageLink.Error()).Flash(r)
			return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
		}
		return web.Fail(err)
	}

	code := ""
	if sub.PaystackSubscriptionCode != nil {
		code = strings.TrimSpace(*sub.PaystackSubscriptionCode)
	}
	if code == "" {
		support.ErrorToast(billingactions.ErrNoManageLink.Error()).Flash(r)
		return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
	}

	svc := services.From(r)
	if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
		support.ErrorToast(billingactions.ErrBillingUnavailable.Error()).Flash(r)
		return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
	}

	link, err := svc.Paystack.GenerateManageLink(r, code)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(link)
}

// Cancel disables recurring Paystack billing (if linked) or ends the active trial.
func Cancel(r *web.Request) *web.Response {
	user, team, errRes := resolveManagedTeamContext(r)
	if errRes != nil {
		return errRes
	}

	sub, err := billingactions.CancelSubscription(r, team, user)
	if err != nil {
		if errors.Is(err, billingactions.ErrNoActiveSubscription) ||
			errors.Is(err, billingactions.ErrBillingUnavailable) ||
			errors.Is(err, billingactions.ErrCancellationCredentialsMissing) {
			support.ErrorToast(err.Error()).Flash(r)
			return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
		}
		return web.Fail(err)
	}

	if sub.Status == enums.SubscriptionStatusNonRenewing.String() {
		support.SuccessToast("Auto-renewal turned off. Access continues through the end of your current period.").Flash(r)
	} else {
		support.SuccessToast("Subscription canceled. Your workspace is now on Starter (Free).").Flash(r)
	}
	return web.Redirect(middleware.TeamPath(team.Slug, "billing"))
}

func resolveTeamContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusUnauthorized)
	}
	team := middleware.CurrentTeam(r)
	if team == nil {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	return user, team, nil
}

func resolveManagedTeamContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user, team, errRes := resolveTeamContext(r)
	if errRes != nil {
		return nil, nil, errRes
	}
	allowed, err := canManageBilling(r, user, team)
	if err != nil {
		return nil, nil, web.Fail(err)
	}
	if !allowed {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	return user, team, nil
}

func canManageBilling(r *web.Request, user *models.User, team *models.Team) (bool, error) {
	if middleware.PlatformAccessTeam(r) != nil || middleware.ImpersonationContext(r) != nil {
		return false, nil
	}
	return policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageSettings)
}
