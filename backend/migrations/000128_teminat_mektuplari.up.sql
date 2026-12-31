-- Teminat Mektupları: idareye verilen banka teminat mektuplarının proje bazlı
-- takibi (Avans, Kesin, Kesin-Fiyat Farkı). PDF'ler polimorfik documents
-- motorunda entity_type='teminat_mektubu', entity_id=<bu tablonun id'si>
-- olarak tutulur.

CREATE TABLE IF NOT EXISTS teminat_mektuplari (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id      UUID        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,

    tur             TEXT        NOT NULL CHECK (tur IN ('avans', 'kesin', 'fiyat_farki')),
    banka           TEXT        NOT NULL,
    mektup_no       TEXT        NOT NULL,

    tutar           NUMERIC(20,2),
    para_birimi     TEXT        NOT NULL DEFAULT 'TRY',

    verilis_tarihi  DATE,
    vade_tarihi     DATE,

    durum           TEXT        NOT NULL DEFAULT 'aktif'
                                 CHECK (durum IN ('aktif', 'iade_edildi', 'nakde_cevrildi', 'iptal')),
    iade_tarihi     DATE,
    aciklama        TEXT,

    created_by      UUID        REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,
    row_version     INTEGER     NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS idx_teminat_mektuplari_project
    ON teminat_mektuplari(project_id) WHERE deleted_at IS NULL;
