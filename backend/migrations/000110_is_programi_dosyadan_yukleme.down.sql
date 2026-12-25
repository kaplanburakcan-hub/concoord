ALTER TABLE schedule_items
    DROP COLUMN IF EXISTS import_id,
    DROP COLUMN IF EXISTS assignments,
    DROP COLUMN IF EXISTS attributes;
DROP TABLE IF EXISTS schedule_imports;
