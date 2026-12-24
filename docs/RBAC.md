# RBAC Spec (NITE)

Precedence: explicit DENY > NITE_ADMIN override > project_role > global_role. Default: DENY.

## Scopes & Roles
- global_role: NITE_ADMIN | MEMBER | GUEST
- project_role: PROJECT_MANAGER | MEMBER | GUEST
- membership_status: INVITED | PENDING | ACTIVE (only ACTIVE enforces project_role)

## Global Permissions
| Action | GUEST | MEMBER | NITE_ADMIN |
| --- | --- | --- | --- |
| admin_panel.read | DENY | DENY | ALLOW |
| global_role.manage | DENY | DENY | ALLOW |
| public_projects.read | ALLOW | ALLOW | ALLOW |
| project.create | DENY | ALLOW | ALLOW |
| project.override_access | DENY | DENY | ALLOW |
| audit_reports.read | DENY | DENY | ALLOW |

## Project Permissions
| Action | GUEST | MEMBER | PROJECT_MANAGER | NITE_ADMIN (global) |
| --- | --- | --- | --- | --- |
| project.read | ALLOW | ALLOW | ALLOW | ALLOW |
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

## Invariants
1. Creator of a project becomes ACTIVE PROJECT_MANAGER on that project.
2. global_role=GUEST can never perform write actions in any project.
3. PROJECT_MANAGER cannot modify global_role or grant NITE_ADMIN.
4. Multi-project access uses multiple memberships; no separate role exists.
5. Every project must retain at least one ACTIVE PROJECT_MANAGER unless NITE_ADMIN intervenes.
