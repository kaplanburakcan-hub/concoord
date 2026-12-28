DROP TRIGGER trg_schedule_item_pozlar_lock ON schedule_item_pozlar;
DROP TRIGGER trg_schedule_dependencies_lock ON schedule_dependencies;
DROP TRIGGER trg_schedule_items_lock ON schedule_items;
DROP FUNCTION schedule_item_pozlar_lock_guard();
DROP FUNCTION schedule_dependencies_lock_guard();
DROP FUNCTION schedule_items_lock_guard();
DROP FUNCTION schedule_assert_unlocked(uuid, text);
DROP TABLE schedule_locks;
DELETE FROM schedule_items WHERE program_type = 'idari';
DELETE FROM schedule_baselines WHERE program_type = 'idari';
ALTER TABLE schedule_baselines DROP CONSTRAINT schedule_baselines_project_program_revision_key;
ALTER TABLE schedule_baselines ADD CONSTRAINT schedule_baselines_project_id_revision_no_key UNIQUE (project_id, revision_no);
DROP INDEX schedule_items_project_wbs_active_key;
CREATE UNIQUE INDEX schedule_items_project_wbs_active_key
    ON schedule_items (project_id, wbs_code) WHERE deleted_at IS NULL;
ALTER TABLE schedule_baselines DROP COLUMN program_type;
ALTER TABLE schedule_items DROP COLUMN program_type;
