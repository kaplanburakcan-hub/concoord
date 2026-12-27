DROP INDEX IF EXISTS uq_personnel_tc;
ALTER TABLE project_personnel
    DROP COLUMN IF EXISTS tc_kimlik_no,
    DROP COLUMN IF EXISTS sgk_giris_tarihi,
    DROP COLUMN IF EXISTS sgk_cikis_tarihi,
    DROP COLUMN IF EXISTS telefon;
