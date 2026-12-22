-- Esnek bütçe: bir kalem, üst kalemin (ör. A2) alt kalemi olabilir. Üst kalemin tutarı
-- alt kalemlerin toplamıdır; genel toplamda yalnızca üst kalem sayılır.
ALTER TABLE project_budget_lines ADD COLUMN IF NOT EXISTS parent_code text NULL;
