-- İş programı ikiye ayrılır: idareye sunulan (idari) ve sahada yürütülen
-- (uygulama). Mevcut programlar uygulama sayılır.
ALTER TABLE schedule_items ADD COLUMN program_type text NOT NULL DEFAULT 'uygulama'
    CHECK (program_type IN ('idari','uygulama'));
ALTER TABLE schedule_baselines ADD COLUMN program_type text NOT NULL DEFAULT 'uygulama'
    CHECK (program_type IN ('idari','uygulama'));

DROP INDEX schedule_items_project_wbs_active_key;
CREATE UNIQUE INDEX schedule_items_project_wbs_active_key
    ON schedule_items (project_id, program_type, wbs_code) WHERE deleted_at IS NULL;

ALTER TABLE schedule_baselines DROP CONSTRAINT schedule_baselines_project_id_revision_no_key;
ALTER TABLE schedule_baselines ADD CONSTRAINT schedule_baselines_project_program_revision_key
    UNIQUE (project_id, program_type, revision_no);

-- Onaylanan idari program kilitlenir; satır varsa kilit açıktır demek değildir,
-- program değiştirilemez demektir.
CREATE TABLE schedule_locks (
    project_id uuid        PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    locked_by  uuid        REFERENCES users(id) ON DELETE SET NULL,
    locked_at  timestamptz NOT NULL DEFAULT now()
);

-- Kilit tek noktada uygulanır: kalem, bağımlılık ve poz bağlantısı yazan her yol.
CREATE FUNCTION schedule_assert_unlocked(pid uuid, ptype text) RETURNS void AS $$
BEGIN
    IF ptype = 'idari'
       AND EXISTS (SELECT 1 FROM schedule_locks WHERE project_id = pid)
       AND EXISTS (SELECT 1 FROM projects WHERE id = pid) THEN
        RAISE EXCEPTION 'idari is programi kilitli' USING ERRCODE = 'IPK01';
    END IF;
END $$ LANGUAGE plpgsql;

CREATE FUNCTION schedule_items_lock_guard() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM schedule_assert_unlocked(OLD.project_id, OLD.program_type);
        RETURN OLD;
    END IF;
    PERFORM schedule_assert_unlocked(NEW.project_id, NEW.program_type);
    RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE FUNCTION schedule_dependencies_lock_guard() RETURNS trigger AS $$
DECLARE item uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN item := OLD.predecessor_id; ELSE item := NEW.predecessor_id; END IF;
    PERFORM schedule_assert_unlocked(project_id, program_type) FROM schedule_items WHERE id = item;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE FUNCTION schedule_item_pozlar_lock_guard() RETURNS trigger AS $$
DECLARE item uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN item := OLD.schedule_item_id; ELSE item := NEW.schedule_item_id; END IF;
    PERFORM schedule_assert_unlocked(project_id, program_type) FROM schedule_items WHERE id = item;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_schedule_items_lock BEFORE INSERT OR UPDATE OR DELETE ON schedule_items
    FOR EACH ROW EXECUTE FUNCTION schedule_items_lock_guard();
CREATE TRIGGER trg_schedule_dependencies_lock BEFORE INSERT OR UPDATE OR DELETE ON schedule_dependencies
    FOR EACH ROW EXECUTE FUNCTION schedule_dependencies_lock_guard();
CREATE TRIGGER trg_schedule_item_pozlar_lock BEFORE INSERT OR UPDATE OR DELETE ON schedule_item_pozlar
    FOR EACH ROW EXECUTE FUNCTION schedule_item_pozlar_lock_guard();
