-- Yüklenicinin kendi personelinin maaşı endirekt "gerçekleşen"e işler.
ALTER TABLE projects ADD COLUMN isveren_katsayisi numeric(6,3) NOT NULL DEFAULT 1
    CHECK (isveren_katsayisi >= 1 AND isveren_katsayisi <= 3);
ALTER TABLE project_personnel ADD COLUMN endirekt_kalem_id uuid NULL
    REFERENCES endirekt_kalemleri (id) ON DELETE SET NULL;
-- Aylık brüt maaş geçmişi: zam, geçmiş ayları değiştirmez.
CREATE TABLE personel_ucretleri (
    personel_id   uuid NOT NULL REFERENCES project_personnel (id) ON DELETE CASCADE,
    gecerli_tarih date NOT NULL,
    brut          numeric(14,2) NOT NULL CHECK (brut >= 0),
    created_by    uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (personel_id, gecerli_tarih)
);
