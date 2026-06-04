# Team Management & Roles

A workspace can have multiple members with one of three roles.

## Roles

| Role     | Can do |
|----------|--------|
| `owner`  | Everything, incl. delete the workspace, manage owners, and the actions below |
| `admin`  | Manage members & invitations, manage MCP endpoint keys, enable/disable the endpoint, plus everything a member can do |
| `member` | Create/edit/delete integrations & tools, import specs, run tools, view analytics & activity |

Enforced restrictions (the rest is shared):

- **Endpoint keys** (create/list/revoke) and **enabling/disabling the endpoint** require `admin`+.
- **Member & invitation management** requires `admin`+. Only an `owner` may grant
  or change the `owner` role, and the **last owner** cannot be demoted or removed.
- **Deleting the workspace** requires `owner`.

Cross-tenant access is impossible regardless of role: non-members get `404`.

## Inviting members

The OSS edition sends no email — creating an invitation returns a one-time
**accept link** you share with the invitee.

```http
POST /api/v1/workspaces/{workspaceID}/invitations
{ "email": "teammate@example.com", "role": "member" }
```

Response includes `token` and `accept_url` (`/invite?token=...`). The invitee:

1. Signs in (or registers) **with the invited email**.
2. Opens the accept link, or `POST /api/v1/invitations/accept { "token": "..." }`.

The email must match the invitation, the token is single-use, and invitations
expire after 7 days. Manage from the dashboard under **Settings → Team**.

## Managing members

```http
GET    /api/v1/workspaces/{workspaceID}/members
PATCH  /api/v1/workspaces/{workspaceID}/members/{userID}   { "role": "admin" }
DELETE /api/v1/workspaces/{workspaceID}/members/{userID}
```

A member may remove themselves (leave). Removing or demoting the last owner is
rejected.

## Email delivery

MCPLoom does not send email itself — invitations surface their accept token/link
in the dashboard for you to share. A self-hosted deployment can wire its own
SMTP/transactional-email provider on top; the token/accept flow is unchanged
either way.
