# RBAC Spec (NITE)

Precedence: explicit DENY > NITE_ADMIN override > project_role > global_role. Default: DENY.

"Explicit DENY" means only the Invariants below. A DENY cell in a table means "not granted by this role"; it does not block the NITE_ADMIN override.

## Scopes & Roles
- global_role: NITE_ADMIN | MEMBER | GUEST
- project_role: PROJECT_MANAGER | MEMBER | GUEST
- membership_status: INVITED | PENDING | ACTIVE | LEFT | REMOVED (only ACTIVE enforces project_role)
- project_visibility: PUBLIC | PRIVATE

## Visibility & Membership
- Visibility is chosen when a project is created and can be changed later (action `project.settings_sensitive.update`).
- Default visibility is PRIVATE, including for projects that already exist.
- A MEMBER requests access to a PRIVATE project only through its link; it is not listed to non-members.
- PUBLIC: GUEST and MEMBER can view it without membership. A MEMBER can join without approval.
- PRIVATE: never visible to a global GUEST. A MEMBER needs an invitation or an approved request to get in.
- Non-members, INVITED and PENDING users are not project members and have no project_role. On a PRIVATE project they have no access.
- INVITED: the project invited the user, who still has to accept. PENDING: the user asked to join and awaits `membership.review`.
- LEFT: the user left by choice. The normal rules apply again, with no invitation needed for a PUBLIC project (a PRIVATE one still needs a request or an invitation).
- REMOVED: someone removed the user. They can only come back by invitation, on PUBLIC projects too.

## Global Permissions
| Action | GUEST | MEMBER | NITE_ADMIN |
| --- | --- | --- | --- |
| admin_panel.read | DENY | DENY | ALLOW |
| global_role.manage | DENY | DENY | ALLOW |
| public_projects.read | ALLOW | ALLOW | ALLOW |
| project.create | DENY | ALLOW | ALLOW |
| public_project.join | DENY | ALLOW | ALLOW |
| private_project.request_access | DENY | ALLOW | ALLOW |
| project.override_access | DENY | DENY | ALLOW |
| audit_reports.read | DENY | DENY | ALLOW |
| user.deactivate | DENY | DENY | ALLOW |

## Project Permissions
`project.read` includes `task.read`.

| Action | GUEST | MEMBER | PROJECT_MANAGER | NITE_ADMIN (global) |
| --- | --- | --- | --- | --- |
| project.read | ALLOW | ALLOW | ALLOW | ALLOW |
| project.leave | ALLOW | ALLOW | ALLOW | ALLOW |
| task.create | DENY | ALLOW | ALLOW | ALLOW |
| task.update | DENY | ALLOW | ALLOW | ALLOW |
| task.assign | DENY | ALLOW | ALLOW | ALLOW |
| task.transition | DENY | ALLOW | ALLOW | ALLOW |
| task.delete | DENY | COND:creator_only | ALLOW | ALLOW |
| member.invite | DENY | DENY | ALLOW | ALLOW |
| membership.review | DENY | DENY | ALLOW | ALLOW |
| project_role.update | DENY | DENY | ALLOW | ALLOW |
| member.remove | DENY | DENY | ALLOW | ALLOW |
| report.generate | DENY | DENY | ALLOW | ALLOW |
| project.settings_sensitive.update | DENY | DENY | ALLOW | ALLOW |
| project.delete | DENY | DENY | DENY | ALLOW |

## Registration
- Anyone can register; a new account is always global_role=GUEST.
- Only a NITE_ADMIN can promote an account to MEMBER or NITE_ADMIN.
- The first NITE_ADMIN comes from server configuration. No default credentials.

## Account Deactivation
- Nitelog is for members of NITe. When someone leaves NITe, their account is deactivated and they lose all access to Nitelog.
- An account is deactivated when `users.deactivated_at` is set; the timestamp records when. There is no separate status column.
- LEFT and REMOVED are about a single project, not about leaving NITe.
- Accounts are deactivated, never deleted. Tasks and other history of the user are kept (no cascade delete).
- A deactivated account cannot log in, and existing sessions are rejected.

## Invariants
1. Creator of a project becomes ACTIVE PROJECT_MANAGER on that project.
2. global_role=GUEST can never perform write actions in any project.
3. PROJECT_MANAGER cannot modify global_role or grant NITE_ADMIN.
4. Multi-project access uses multiple memberships; no separate role exists.
5. Every project must retain at least one ACTIVE PROJECT_MANAGER unless NITE_ADMIN intervenes.
6. A global GUEST can never view a PRIVATE project, whatever the membership record says.
7. PROJECT_MANAGER may demote other PROJECT_MANAGERs, subject to invariant 5.

## Integrations
- Each project may configure its own GitHub repository. Without one, no issue is created.
- With a repository configured, one task = one GitHub issue. Only users allowed to `task.create` can trigger it.
- A PRIVATE project may only use a private repository.

## Out of Scope For Now
- Microsoft / UNIJORGE sign-in and Microsoft 365 integrations.
