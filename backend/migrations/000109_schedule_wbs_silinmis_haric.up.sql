-- WBS kodu tekilliği yalnız silinmemiş kalemlerde geçerli olsun: yumuşak
-- silinen programın kodları yeni programı engellemesin.
ALTER TABLE schedule_items DROP CONSTRAINT IF EXISTS schedule_items_project_id_wbs_code_key;
CREATE UNIQUE INDEX schedule_items_project_wbs_active_key
    ON schedule_items (project_id, wbs_code) WHERE deleted_at IS NULL;
