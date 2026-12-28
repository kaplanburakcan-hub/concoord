ALTER TABLE project_budget_lines DROP CONSTRAINT project_budget_lines_amount_check;
ALTER TABLE project_budget_lines ADD CONSTRAINT project_budget_lines_amount_check CHECK (amount >= 0) NOT VALID;
