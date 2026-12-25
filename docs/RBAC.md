# RBAC Spec (NITE)

Precedence: explicit DENY > NITE_ADMIN override > project_role > global_role. Default: DENY.

"Explicit DENY" means only the Invariants below. A DENY cell in a table means "not granted by this role"; it does not block the NITE_ADMIN override.

## Scopes & Roles
- Guest: a visitor with no account and no login. It is not a role that an account holds.
- global_role (accounts only): NITE_ADMIN | MEMBER
- project_role: PROJECT_MANAGER | MEMBER
- membership_status: INVITED | PENDING | ACTIVE | LEFT | REMOVED (only ACTIVE enforces project_role)
- project_visibility: PUBLIC | PRIVATE

## Visibility & Membership
- Visibility is chosen when a project is created and can be changed later (action `project.settings_sensitive.update`).
- Default visibility is PRIVATE, including for projects that already exist.
- A MEMBER requests access to a PRIVATE project only through its link; it is not listed to non-members.
- PUBLIC: anyone can view it, without membership and without an account. A MEMBER can join without approval.
- PRIVATE: never visible to a guest. A MEMBER needs an invitation or an approved request to get in.
- Non-members, INVITED and PENDING users are not project members and have no project_role. On a PRIVATE project they have no access.
- INVITED: the project invited the user, who still has to accept. PENDING: the user asked to join and awaits `membership.review`.
- LEFT: the user left by choice. The normal rules apply again, with no invitation needed for a PUBLIC project (a PRIVATE one still needs a request or an invitation).
- REMOVED: someone removed the user. They can only come back by invitation, on PUBLIC projects too. An invitation that is declined or cancelled does not erase the removal.
- Whoever joins, or comes back, starts as project_role=MEMBER. A former PROJECT_MANAGER has to be promoted again.
- Inviting someone who is PENDING lets them in at once, because both sides agreed. The same happens when an INVITED user asks to join.
- An invitation that is declined or cancelled, and a request that is rejected or cancelled, ends without a membership. The person can ask again.
- A NITE_ADMIN can join any project without approval.
- Every ACTIVE member can see who else is ACTIVE. Only those with `member.invite` and `membership.review` see who is INVITED or PENDING.
- Whoever has the link of a PRIVATE project can learn that it exists, but sees its name only after an invitation.

## Global Permissions
| Action | Guest (no account) | MEMBER | NITE_ADMIN |
| --- | --- | --- | --- |
| admin_panel.read | DENY | DENY | ALLOW |
| global_role.manage | DENY | DENY | ALLOW |
| public_projects.read | ALLOW | ALLOW | ALLOW |
| project.create | DENY | ALLOW | ALLOW |
| public_project.join | DENY | ALLOW | ALLOW |
| private_project.request_access | DENY | ALLOW | ALLOW |
| project.override_access | DENY | DENY | ALLOW |
| audit_reports.read | DENY | DENY | ALLOW |
| user.approve | DENY | DENY | ALLOW |
| user.invite | DENY | DENY | ALLOW |
| user.deactivate | DENY | DENY | ALLOW |
| user.reactivate | DENY | DENY | ALLOW |

## Project Permissions
`project.read` includes `task.read`.

| Action | MEMBER | PROJECT_MANAGER | NITE_ADMIN (global) |
| --- | --- | --- | --- |
| project.read | ALLOW | ALLOW | ALLOW |
| project.leave | ALLOW | ALLOW | ALLOW |
| task.create | ALLOW | ALLOW | ALLOW |
| task.update | ALLOW | ALLOW | ALLOW |
| task.assign | ALLOW | ALLOW | ALLOW |
| task.transition | ALLOW | ALLOW | ALLOW |
| task.delete | COND:creator_only | ALLOW | ALLOW |
| member.invite | DENY | ALLOW | ALLOW |
| membership.review | DENY | ALLOW | ALLOW |
| project_role.update | DENY | ALLOW | ALLOW |
| member.remove | DENY | ALLOW | ALLOW |
| report.generate | DENY | ALLOW | ALLOW |
| project.settings_sensitive.update | DENY | ALLOW | ALLOW |
| project.delete | DENY | DENY | ALLOW |

## Registration
- Registration is not open: an account needs an approval or an invitation from a NITE_ADMIN before it can be used.
- An approved or invited account is global_role=MEMBER.
- Only a NITE_ADMIN can promote an account to NITE_ADMIN, or make a NITE_ADMIN a MEMBER again.
- The first NITE_ADMIN comes from server configuration. No default credentials.

## Account Deactivation
- Nitelog is for members of NITe. When someone leaves NITe, their account is deactivated and they lose the access it gave them.
- A former member can still view PUBLIC projects, like any other visitor. There is no exception for them.
- A former member who returns to NITe gets the same account back: a NITE_ADMIN reactivates it.
- An account is deactivated when `users.deactivated_at` is set; the timestamp records when. There is no separate status column.
- LEFT and REMOVED are about a single project, not about leaving NITe.
- Accounts are deactivated, never deleted. The only exception is a registration that was never approved. Tasks and other history of the user are kept (no cascade delete).
- A deactivated account cannot log in, and existing sessions are rejected.

## Invariants
1. Creator of a project becomes ACTIVE PROJECT_MANAGER on that project.
2. A guest can never perform write actions in any project.
3. PROJECT_MANAGER cannot modify global_role or grant NITE_ADMIN.
4. Multi-project access uses multiple memberships; no separate role exists.
5. Every project must retain at least one ACTIVE PROJECT_MANAGER unless NITE_ADMIN intervenes. A manager whose account is deactivated does not count.
6. A guest can never view a PRIVATE project.
7. PROJECT_MANAGER may demote other PROJECT_MANAGERs, subject to invariant 5.
8. A NITE_ADMIN cannot deactivate or demote their own account, so at least one active NITE_ADMIN always remains.

## Integrations
- Each project may configure its own GitHub repository. Without one, no issue is created.
- With a repository configured, one task = one GitHub issue. Only users allowed to `task.create` can trigger it. The task keeps a link to its issue.
- A PRIVATE project may only use a private repository.

## Out of Scope For Now
- Microsoft / UNIJORGE sign-in and Microsoft 365 integrations.
