-- Proje bütçesi: her kayıt tam bir bütçe snapshot'ıdır (revizyon = yeni tam kopya).
-- revision_no 0 = başlangıç bütçesi; sonraki revizyonlar 1, 2, ... olarak eklenir.
CREATE TABLE project_budgets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   uuid NOT NULL REFERENCES projects (id) ON DELETE RESTRICT,
    revision_no  integer NOT NULL CHECK (revision_no >= 0),
    reason       text NOT NULL DEFAULT '',
    created_by   uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, revision_no)
);

CREATE TABLE project_budget_lines (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_id   uuid NOT NULL REFERENCES project_budgets (id) ON DELETE CASCADE,
    group_code  text NOT NULL,
    line_code   text NOT NULL,
    name        text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('amount', 'percent')),
    rate_pct    numeric(9,4) NULL CHECK (rate_pct IS NULL OR (rate_pct >= 0 AND rate_pct <= 100)),
    amount      numeric(18,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    note        text NOT NULL DEFAULT '',
    sort_order  integer NOT NULL DEFAULT 0,
    UNIQUE (budget_id, line_code)
);
