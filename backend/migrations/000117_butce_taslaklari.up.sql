-- Migration 000117 — Bütçe taslakları. Taslak, onaylanan bütçe revizyonlarından
-- ayrıdır: künye Yapım Bütçesi'ni ve revizyon geçmişini değiştirmez.
CREATE TABLE project_budget_drafts (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    draft_no    integer NOT NULL CHECK (draft_no > 0),
    name        text NOT NULL,
    lines       jsonb NOT NULL,
    created_by  uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, draft_no)
);
