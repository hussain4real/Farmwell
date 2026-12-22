package teams

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/enums"
	"app/models"
)

var (
	reservedPrefixesMu sync.RWMutex
	reservedPrefixes   = map[string]struct{}{}
)

var staticReservedTeamNames = map[string]struct{}{
	"300": {}, "302": {}, "400": {}, "401": {}, "402": {}, "403": {}, "404": {}, "405": {}, "406": {}, "407": {},
	"408": {}, "409": {}, "410": {}, "411": {}, "412": {}, "413": {}, "414": {}, "415": {}, "416": {}, "417": {},
	"418": {}, "419": {}, "420": {}, "421": {}, "422": {}, "423": {}, "424": {}, "425": {}, "426": {}, "427": {},
	"428": {}, "429": {}, "430": {}, "431": {}, "500": {}, "501": {}, "502": {}, "503": {}, "504": {}, "505": {},
	"506": {}, "507": {}, "508": {}, "509": {}, "510": {}, "511": {}, "693": {}, "694": {}, "695": {}, "900": {},
	"about": {}, "account": {}, "accounts": {}, "accountspayable": {}, "accounts-payable": {}, "accountsreceivable": {},
	"accounts-receivable": {}, "admin": {}, "advisories": {}, "anonymous": {}, "any": {}, "api": {}, "app": {},
	"app-version": {}, "apps": {}, "attributes": {}, "auth": {}, "billing": {}, "bills": {}, "blob": {}, "blog": {},
	"bounty": {}, "branches": {}, "business": {}, "businesses": {}, "cache": {}, "careers": {}, "case-studies": {},
	"categories": {}, "central": {}, "certification": {}, "changelog": {}, "chat": {}, "cla": {}, "claim": {},
	"claims": {}, "cloud": {}, "codereview": {}, "code-review": {}, "code-reviews": {}, "collection": {},
	"collections": {}, "comments": {}, "commit": {}, "commits": {}, "companies": {}, "compare": {}, "contact": {},
	"contributing": {}, "cookbook": {}, "copilot": {}, "coupons": {}, "customer": {}, "customer-stories": {},
	"customers": {}, "dashboard": {}, "dashboard-feed": {}, "dashboards": {}, "delete": {}, "deploy": {}, "design": {},
	"develop": {}, "developer": {}, "diff": {}, "discover": {}, "discussions": {}, "downloads": {}, "downtime": {},
	"editor": {}, "editors": {}, "edu": {}, "education": {}, "email": {}, "enterprise": {}, "events": {}, "explore": {},
	"featured": {}, "features": {}, "files": {}, "fixtures": {}, "forgot-password": {}, "forked": {}, "fraud": {},
	"garage": {}, "gist": {}, "gists": {}, "graphs": {}, "groups": {}, "guide": {}, "guides": {}, "help": {},
	"help-wanted": {}, "home": {}, "hooks": {}, "hosting": {}, "hovercards": {}, "identity": {}, "images": {},
	"inbox": {}, "index": {}, "individual": {}, "info": {}, "integration": {}, "interfaces": {}, "introduction": {},
	"invalid-email-address": {}, "invitations": {}, "investors": {}, "invoice": {}, "invoices": {}, "issues": {},
	"jobs": {}, "join": {}, "journal": {}, "journals": {}, "lab": {}, "labs": {}, "languages": {}, "launch": {},
	"layouts": {}, "learn": {}, "legal": {}, "library": {}, "linux": {}, "listings": {}, "lists": {}, "livewire": {},
	"login": {}, "logout": {}, "logos": {}, "mac": {}, "maintenance": {}, "malware": {}, "man": {}, "mariadb": {},
	"marketing": {}, "marketplace": {}, "mention": {}, "mentioned": {}, "mentioning": {}, "mentions": {},
	"migrating": {}, "milestones": {}, "mine": {}, "mirrors": {}, "mobile": {}, "my-investments": {}, "mysql": {},
	"n8n": {}, "navigation": {}, "network": {}, "network-rules": {}, "new": {}, "news": {}, "none": {}, "nonprofit": {},
	"nonprofits": {}, "notices": {}, "notifications": {}, "oauth": {}, "offer": {}, "open-source": {}, "org": {},
	"organisations": {}, "organizations": {}, "orgs": {}, "pages": {}, "partners": {}, "passkeys": {}, "pay": {},
	"payable": {}, "payments": {}, "percona": {}, "personal": {}, "plans": {}, "platform": {}, "plugins": {},
	"popular": {}, "popularity": {}, "posts": {}, "postgres": {}, "postgresql": {}, "press": {}, "preview": {},
	"pricing": {}, "privacy": {}, "professional": {}, "projects": {}, "pulls": {}, "raw": {}, "readme": {},
	"recommendations": {}, "receivable": {}, "redeem": {}, "register": {}, "releases": {}, "render": {}, "reply": {},
	"repositories": {}, "reset-password": {}, "resources": {}, "restore": {}, "revert": {}, "review": {}, "reviews": {},
	"save-net-neutrality": {}, "saved": {}, "scraping": {}, "search": {}, "security": {}, "services": {},
	"sessions": {}, "settings": {}, "shareholders": {}, "shop": {}, "showcases": {}, "signin": {}, "sign-in": {},
	"signup": {}, "sign-up": {}, "site": {}, "socials": {}, "spam": {}, "sponsors": {}, "ssh": {}, "staff": {},
	"starred": {}, "stars": {}, "start": {}, "static": {}, "status": {}, "statuses": {}, "storage": {}, "store": {},
	"stories": {}, "stripe": {}, "styleguide": {}, "subscriptions": {}, "suggest": {}, "suggestion": {},
	"suggestions": {}, "support": {}, "suspended": {}, "suspension": {}, "talks": {}, "teach": {}, "teacher": {},
	"teachers": {}, "teaching": {}, "team": {}, "teams": {}, "ten": {}, "terms": {}, "timeline": {}, "topic": {},
	"topics": {}, "tos": {}, "tour": {}, "train": {}, "training": {}, "translations": {}, "tree": {}, "trending": {},
	"two-factor-challenge": {}, "undefined": {}, "up": {}, "update": {}, "updates": {}, "upstash": {}, "user": {},
	"username": {}, "users": {}, "visualization": {}, "watching": {}, "webhooks": {}, "wiki": {}, "wikis": {},
	"windows": {}, "works-with": {}, "www": {}, "www0": {}, "www1": {}, "www2": {}, "www3": {}, "www4": {},
	"www5": {}, "www6": {}, "www7": {}, "www8": {}, "www9": {}, "zones": {},
}

// RegisterReservedRoutePrefixes records additional top-level route prefixes as reserved team names.
func RegisterReservedRoutePrefixes(prefixes ...string) {
	reservedPrefixesMu.Lock()
	defer reservedPrefixesMu.Unlock()

	for _, prefix := range prefixes {
		normalized := strings.ToLower(strings.Trim(strings.TrimSpace(prefix), "/"))
		if normalized == "" || strings.Contains(normalized, "{") {
			continue
		}
		if idx := strings.IndexByte(normalized, '/'); idx >= 0 {
			normalized = normalized[:idx]
		}
		if normalized != "" {
			reservedPrefixes[normalized] = struct{}{}
		}
	}
}

// IsReservedTeamName reports whether name or its generated slug matches a reserved word or route prefix.
func IsReservedTeamName(name string) bool {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if isReservedTeamToken(normalized) {
		return true
	}

	slug := models.SlugifyTeamName(name)
	return slug != normalized && isReservedTeamToken(slug)
}

func isReservedTeamToken(token string) bool {
	if models.IsReservedTeamRouteSegment(token) {
		return true
	}
	if _, ok := staticReservedTeamNames[token]; ok {
		return true
	}

	reservedPrefixesMu.RLock()
	_, ok := reservedPrefixes[token]
	reservedPrefixesMu.RUnlock()
	return ok
}

// TeamNameRule rejects reserved team names.
func TeamNameRule() rule.Func {
	return func(_ context.Context, field validation.Field) error {
		value, ok := field.Value.(string)
		if !ok {
			return nil
		}
		if IsReservedTeamName(value) {
			return field.Fail("This team name is reserved and cannot be used.")
		}
		return nil
	}
}

// CheckUniqueTeamInvitation mirrors App\Rules\UniqueTeamInvitation and returns a user-facing
// error message when the recipient is already a team member or has a pending invitation.
func CheckUniqueTeamInvitation(ctx context.Context, team *models.Team, attribute string, value string) (string, error) {
	column := "email"
	if attribute == "phone" {
		column = "phone"
	}

	recipient := strings.ToLower(strings.TrimSpace(value))
	if recipient == "" {
		return "", nil
	}

	isMember, err := db.Table("team_members").
		Join("users", "users.id", "=", "team_members.user_id").
		Where("team_members.team_id", "=", team.ID).
		WhereRaw("LOWER(users."+column+") = ?", recipient).
		Exists(ctx)
	if err != nil {
		return "", err
	}
	if isMember {
		return "This user is already a member of the team.", nil
	}

	now := date.Now(ctx).UTC()
	hasPending, err := db.Table("team_invitations").
		Where("team_id", "=", team.ID).
		WhereRaw("LOWER("+column+") = ?", recipient).
		WhereNull("accepted_at").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("expires_at").OrWhere("expires_at", ">", now)
		}).
		Exists(ctx)
	if err != nil {
		return "", err
	}
	if hasPending {
		return "An invitation has already been sent to this recipient.", nil
	}

	return "", nil
}

// UniqueTeamInvitationRule validates that an email or phone recipient is not already
// a member or holding an unexpired pending invitation for team.
func UniqueTeamInvitationRule(team *models.Team, attribute string) rule.Func {
	return func(ctx context.Context, field validation.Field) error {
		var value string
		switch v := field.Value.(type) {
		case string:
			value = v
		case *string:
			if v == nil {
				return nil
			}
			value = *v
		default:
			return nil
		}

		msg, err := CheckUniqueTeamInvitation(ctx, team, attribute, value)
		if err != nil {
			return err
		}
		if msg != "" {
			return field.Fail(msg)
		}
		return nil
	}
}

// ValidateTeamInvitation mirrors App\Rules\ValidTeamInvitation and returns a validation
// message when invitation cannot be accepted by user at now, or "" when valid.
func ValidateTeamInvitation(invitation *models.TeamInvitation, user *models.User, now time.Time) string {
	if invitation == nil || user == nil {
		return "This invitation was sent to a different email address."
	}
	if invitation.IsAccepted() {
		return "This invitation has already been accepted."
	}
	if invitation.IsExpired(now) {
		return "This invitation has expired."
	}
	if invitation.Email == nil || user.Email == nil || !strings.EqualFold(*invitation.Email, *user.Email) {
		return "This invitation was sent to a different email address."
	}

	return ""
}

// EnsureTeamRoleAssignable checks whether role belongs to the assignable (non-owner) roles.
func EnsureTeamRoleAssignable(role enums.TeamRole) bool {
	return role.Valid() && role != enums.TeamRoleOwner
}

// ValidationError carries a field-scoped validation message for team actions.
type ValidationError struct {
	Field   string
	Message string
}

// NewValidationError builds a field-scoped team action validation error.
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

func (e *ValidationError) Error() string {
	return e.Message
}

// ToValidationErrors converts the error to validation.Errors for HTTP responses.
func (e *ValidationError) ToValidationErrors() validation.Errors {
	var errs validation.Errors
	errs.Add(e.Field, e.Message)
	return errs
}
