-- KDV / Stopaj / Damga Vergisi muafiyetleri (proje tanımında girilir).
-- Oranlar 000073'te eklenen kdv_pct / stopaj_pct / damga_pct alanlarında tutulur.
ALTER TABLE project_main_contracts
    ADD COLUMN IF NOT EXISTS kdv_muaf           boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS stopaj_muaf        boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS damga_muaf         boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS muafiyet_aciklama  text    NOT NULL DEFAULT '';
