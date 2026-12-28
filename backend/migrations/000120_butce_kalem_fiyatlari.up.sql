-- Keşif kalemi bazında bütçe birim fiyatları: {keşif_kalemi_id: fiyat}.
-- NULL = bütçe yalnız disiplin toplamlarıyla girilmiş.
ALTER TABLE project_budgets ADD COLUMN item_prices jsonb;
ALTER TABLE project_budget_drafts ADD COLUMN item_prices jsonb;
