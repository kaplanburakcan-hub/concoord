-- parent_code kolonu kaldırılır; alt kalemler düz kalemlere dönüşmez, bu yüzden bu revizyonlar geri alınamaz.
ALTER TABLE project_budget_lines DROP COLUMN IF EXISTS parent_code;
