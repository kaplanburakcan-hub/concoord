ALTER TABLE schedule_dependencies
    DROP COLUMN IF EXISTS link_kind,
    DROP COLUMN IF EXISTS lag_percent;

ALTER TABLE schedule_items
    DROP COLUMN IF EXISTS planned_finish,
    DROP COLUMN IF EXISTS planned_start,
    DROP COLUMN IF EXISTS duration_days,
    DROP COLUMN IF EXISTS crew_size,
    DROP COLUMN IF EXISTS base_productivity,
    DROP COLUMN IF EXISTS unit,
    DROP COLUMN IF EXISTS quantity,
    DROP COLUMN IF EXISTS team,
    DROP COLUMN IF EXISTS activity_type,
    DROP COLUMN IF EXISTS source_code;
