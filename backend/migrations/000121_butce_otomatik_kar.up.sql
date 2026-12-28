-- Müteahhit karı sözleşme bedelinden hesaplanır; maliyet bedeli aşarsa eksiye düşer.
ALTER TABLE project_budget_lines DROP CONSTRAINT project_budget_lines_amount_check;
ALTER TABLE project_budget_lines ADD CONSTRAINT project_budget_lines_amount_check
    CHECK (amount >= 0 OR group_code = 'G');
