package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/enums"
	"app/models"
)

// ManagePlatform reports whether the authenticated user holds the Super Admin platform role.
func ManagePlatform() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(IsSuperAdmin(user))
	}
}

// IsSuperAdmin reports whether user has the super_admin platform role.
func IsSuperAdmin(user *models.User) bool {
	return user != nil && platformRoleOf(user) == enums.PlatformRoleSuperAdmin
}

func platformRoleOf(user *models.User) enums.PlatformRole {
	if user == nil || user.PlatformRole == nil {
		return ""
	}

	return enums.PlatformRole(*user.PlatformRole)
}
