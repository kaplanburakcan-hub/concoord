-- Silinmiş kalemlerle aynı kodu taşıyan kayıt varsa bu geri alma başarısız olur.
DROP INDEX IF EXISTS schedule_items_project_wbs_active_key;
ALTER TABLE schedule_items ADD CONSTRAINT schedule_items_project_id_wbs_code_key UNIQUE (project_id, wbs_code);
