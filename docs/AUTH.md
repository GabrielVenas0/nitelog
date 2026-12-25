# Auth Spec (NITE)

Authentication only. Roles and permissions live in [RBAC.md](RBAC.md).

## Decision
Server-side sessions replace JWT, so that logout and account deactivation take effect immediately.

## Session
- Cookie with a random opaque token (32 bytes): `HttpOnly`, `Secure` (production), `SameSite=Lax`.
- The database stores only the SHA-256 hash of the token.
- Expires after 24 h without use, and always after 7 days.
- Logout deletes the current session. Deactivation (for example, when someone leaves NITe) deletes all sessions of the user.

## Request Order
valid session -> active account -> role -> permission. Checked in the backend on every request.

Viewing a PUBLIC project needs no session. A request without one is a guest and gets only what [RBAC.md](RBAC.md) allows guests.

## Accounts
- Registering does not log anyone in by itself: the account needs an approval or an invitation from a NITE_ADMIN first.
- A deactivated account cannot log in until a NITE_ADMIN reactivates it. Its old sessions stay deleted, so the user logs in again.

## Passwords and Abuse
- bcrypt; minimum 8 characters.
- Rate limit on login and registration.
- Check `Origin` on state-changing requests.

## Frontend
- No tokens in `localStorage`.
- Call `/auth/me` on load. On `401`, clear the query cache and go to login.
- Logout button that calls the API and clears the query cache.

## Schema (step 1)
Migrations with `goose`, in `backend/sql/schema`, applied when the API starts. No real data existed, so the database is recreated from scratch.

This is the schema as merged. It still has `GUEST` as a `global_role` and as its default, which the rules in [RBAC.md](RBAC.md) no longer allow. A later migration has to remove it.

| Table | Change |
| --- | --- |
| users | `global_role` in (`GUEST`, `MEMBER`, `NITE_ADMIN`), default `GUEST`; `deactivated_at` nullable |
| sessions (new) | `token_hash` PK, `user_id`, `created_at`, `last_used_at`, `expires_at` |
| projects | `visibility` in (`PUBLIC`, `PRIVATE`), default `PRIVATE`; `github_repo` nullable; unique `name` |
| projects_members | `role` in (`PROJECT_MANAGER`, `MEMBER`, `GUEST`); `status` in (`INVITED`, `PENDING`, `ACTIVE`, `LEFT`, `REMOVED`) |
| foreign keys to users | no cascade delete (accounts are only deactivated) |
