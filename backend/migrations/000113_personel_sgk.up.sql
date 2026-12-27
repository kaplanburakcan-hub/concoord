-- Migration 000113 — SGK'lı çalışan bilgileri. Personel sistem kullanıcısı
-- değildir; T.C. kimlik no proje içinde tekildir (toplu yüklemede eşleşme anahtarı).
ALTER TABLE project_personnel
    ADD COLUMN tc_kimlik_no     text NULL,
    ADD COLUMN sgk_giris_tarihi date NULL,
    ADD COLUMN sgk_cikis_tarihi date NULL,
    ADD COLUMN telefon          text NULL;
CREATE UNIQUE INDEX uq_personnel_tc ON project_personnel (project_id, tc_kimlik_no)
    WHERE tc_kimlik_no IS NOT NULL;
