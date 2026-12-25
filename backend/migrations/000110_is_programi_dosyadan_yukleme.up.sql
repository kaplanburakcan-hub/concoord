-- Dosyadan yüklenen iş programları (.mpp / .xer / .xml). Orijinal dosya
-- saklanır; dosyadaki ek alanlar ve kaynak atamaları kalem üzerinde durur.
CREATE TABLE schedule_imports (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    file_name   text        NOT NULL,
    file_format text        NOT NULL CHECK (file_format IN ('mpp','xer','xml')),
    content     bytea       NOT NULL,
    columns     jsonb       NOT NULL DEFAULT '[]',
    created_by  uuid        REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_schedule_imports_project ON schedule_imports (project_id);

ALTER TABLE schedule_items
    ADD COLUMN attributes  jsonb,
    ADD COLUMN assignments jsonb,
    ADD COLUMN import_id   uuid REFERENCES schedule_imports(id) ON DELETE SET NULL;
