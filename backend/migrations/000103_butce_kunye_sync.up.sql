-- Mevcut projelerde künye Yapım Bütçesi'ni son bütçe revizyonunun genel toplamına eşitle.
-- Bundan sonra bu değer her revizyon kaydında otomatik güncellenir (budget/handler.go).
UPDATE projects p
SET budget_total = t.toplam
FROM (
    SELECT b.project_id, SUM(l.amount) AS toplam
    FROM project_budgets b
    JOIN project_budget_lines l ON l.budget_id = b.id
    WHERE b.revision_no = (SELECT MAX(pb.revision_no) FROM project_budgets pb WHERE pb.project_id = b.project_id)
    GROUP BY b.project_id
) t
WHERE p.id = t.project_id;
