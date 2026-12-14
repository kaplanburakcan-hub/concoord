ALTER TABLE project_main_contracts
    DROP COLUMN IF EXISTS kdv_muaf,
    DROP COLUMN IF EXISTS stopaj_muaf,
    DROP COLUMN IF EXISTS damga_muaf,
    DROP COLUMN IF EXISTS muafiyet_aciklama;
