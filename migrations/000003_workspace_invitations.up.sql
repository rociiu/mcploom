-- Pending invitations to join a workspace.
--
-- We have no email delivery in the OSS edition, so creating an invitation
-- returns a one-time token (link) the inviter shares out-of-band. Only the
-- token's SHA-256 hash is stored. The invitee accepts while logged in with the
-- invited email.

CREATE TABLE workspace_invitations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email        TEXT NOT NULL,
    role         TEXT NOT NULL DEFAULT 'member', -- admin | member
    token_hash   TEXT NOT NULL UNIQUE,
    invited_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    accepted_at  TIMESTAMPTZ
);

CREATE INDEX idx_invitations_workspace ON workspace_invitations(workspace_id);
-- One active (unaccepted) invitation per email per workspace.
CREATE UNIQUE INDEX idx_invitations_unique_pending
    ON workspace_invitations(workspace_id, lower(email))
    WHERE accepted_at IS NULL;
