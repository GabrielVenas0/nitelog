// Package rbac names the roles and statuses defined in docs/RBAC.md.
// The values must match the CHECK constraints in sql/schema.
package rbac

const (
	GlobalRoleGuest     = "GUEST"
	GlobalRoleMember    = "MEMBER"
	GlobalRoleNiteAdmin = "NITE_ADMIN"
)

const (
	ProjectRoleManager = "PROJECT_MANAGER"
	ProjectRoleMember  = "MEMBER"
	ProjectRoleGuest   = "GUEST"
)

const (
	MembershipInvited = "INVITED"
	MembershipPending = "PENDING"
	MembershipActive  = "ACTIVE"
	MembershipLeft    = "LEFT"
	MembershipRemoved = "REMOVED"
)
