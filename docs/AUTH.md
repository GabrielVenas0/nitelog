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
valid session -> approved and active account -> role -> permission. Checked in the backend on every request.

Viewing a PUBLIC project needs no session. A request without one is a guest and gets only what [RBAC.md](RBAC.md) allows guests.

## Accounts
- Registering does not log anyone in by itself: the account needs an approval or an invitation from a NITE_ADMIN first.
- Without an invitation, the account waits (`users.approved_at` is empty) and cannot log in. A NITE_ADMIN approves it, or rejects it, which deletes it.
- An invitation is a link for one email. It works once, for 7 days, and a NITE_ADMIN can cancel it. Inviting the same email again replaces the link. The admin sends the link; Nitelog sends no email.
- Registering through an invitation approves the account and logs the person in.
- The database stores only the SHA-256 hash of the invitation token.
- A deactivated account cannot log in until a NITE_ADMIN reactivates it. Its old sessions stay deleted, so the user logs in again.

## Passwords and Abuse
- bcrypt; minimum 8 characters.
- Rate limit, counted per network address in the memory of the server:
  - Login: 10 wrong passwords for one account, or 50 for any accounts, in 15 minutes. Correct logins do not count.
  - Registration: 30 attempts in 1 hour.
  - Behind a proxy, every request comes from the address of the proxy. Before hosting Nitelog behind one, the API has to read the real address that the proxy sends.
- State-changing requests from a browser are accepted only from the address of the frontend (`Origin`).

## Frontend
- No tokens in `localStorage`.
- Call `/auth/me` on load. On `401`, clear the query cache and go to login.
- Logout button that calls the API and clears the query cache.

## Schema (step 1)
Migrations with `goose`, in `backend/sql/schema`, applied when the API starts. No real data existed, so the database is recreated from scratch.

| Table | Change |
| --- | --- |
| users | `global_role` in (`MEMBER`, `NITE_ADMIN`), default `MEMBER`; `approved_at` nullable; `deactivated_at` nullable |
| sessions (new) | `token_hash` PK, `user_id`, `created_at`, `last_used_at`, `expires_at` |
| invitations (new) | `token_hash` unique, `email`, `created_by`, `expires_at`, `used_at`; one open invitation per email |
| projects | `visibility` in (`PUBLIC`, `PRIVATE`), default `PRIVATE`; `github_repo` nullable; unique `name` |
| projects_members | `role` in (`PROJECT_MANAGER`, `MEMBER`); `status` in (`INVITED`, `PENDING`, `ACTIVE`, `LEFT`, `REMOVED`); `removed_at` nullable |
| foreign keys to users | no cascade delete (accounts are only deactivated) |

The second migration closed registration. Accounts that had registered as `GUEST` became members waiting for approval, because nobody had approved them.

Migration 005 removed the project role `GUEST`. An ACTIVE project guest became a `PENDING` member, so that a manager decides whether they get write access.
