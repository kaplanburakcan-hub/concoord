-- Direkt gider yeri: sipariş, personel ve kiralık makine ya bir endirekt kaleme
-- ya da direkt bir disipline (keşif kategorisi) yazılır. NULL: direkt seçilmemiş.
ALTER TABLE purchase_orders   ADD COLUMN direkt_disiplin text NULL;
ALTER TABLE project_personnel ADD COLUMN direkt_disiplin text NULL;
ALTER TABLE project_machines  ADD COLUMN direkt_disiplin text NULL;
