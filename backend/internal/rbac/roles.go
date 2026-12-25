// Package rbac names the roles and statuses defined in docs/RBAC.md.
// The values must match the CHECK constraints in sql/schema.
package rbac

const (
	GlobalRoleMember    = "MEMBER"
	GlobalRoleNiteAdmin = "NITE_ADMIN"

	ProjectRoleManager = "PROJECT_MANAGER"
	ProjectRoleMember  = "MEMBER"

	VisibilityPublic  = "PUBLIC"
	VisibilityPrivate = "PRIVATE"

	MembershipInvited = "INVITED"
	MembershipPending = "PENDING"
	MembershipActive  = "ACTIVE"
	MembershipLeft    = "LEFT"
	MembershipRemoved = "REMOVED"
)
