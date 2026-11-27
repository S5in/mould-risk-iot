-- Alerts: a room whose risk has stayed high for a sustained time.
-- One row per episode: opened when the rule fires, closed (ended_at set)
-- when conditions have been back below high long enough.
CREATE TABLE IF NOT EXISTS alerts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL REFERENCES organisations(id),
    room_id    uuid NOT NULL REFERENCES rooms(id),
    level      text NOT NULL CHECK (level IN ('medium', 'high')),
    started_at timestamptz NOT NULL,   -- when the sustained high run began
    ended_at   timestamptz,            -- NULL while the alert is open
    reason     text NOT NULL,          -- plain-language explanation shown to the user
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT alerts_end_after_start CHECK (ended_at IS NULL OR ended_at >= started_at)
);

-- At most one open alert per room, enforced by the database itself, so two
-- checker runs at once can never open duplicates.
CREATE UNIQUE INDEX IF NOT EXISTS alerts_one_open_per_room ON alerts (room_id) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS alerts_org_started_idx ON alerts (org_id, started_at DESC);
