package support

import "app/enums"

type UserTeam struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	IsPersonal bool    `json:"isPersonal"`
	Role       *string `json:"role"`
	RoleLabel  *string `json:"roleLabel"`
	IsCurrent  *bool   `json:"isCurrent,omitempty"`
}

func NewUserTeam(
	id int64,
	name string,
	slug string,
	isPersonal bool,
	role *enums.TeamRole,
	isCurrent *bool,
) UserTeam {
	var roleValue *string
	var roleLabel *string
	if role != nil {
		v := role.String()
		l := role.Label()
		roleValue = &v
		roleLabel = &l
	}

	return UserTeam{
		ID:         id,
		Name:       name,
		Slug:       slug,
		IsPersonal: isPersonal,
		Role:       roleValue,
		RoleLabel:  roleLabel,
		IsCurrent:  clonePtr(isCurrent),
	}
}
