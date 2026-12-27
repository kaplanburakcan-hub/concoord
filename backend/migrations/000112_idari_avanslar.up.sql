-- Migration 000112 — İdareden alınan avanslar. Avans tahsilatı nakit akışına
-- giriştir; geri alınması idari hakedişlerin "Avans Mahsubu" satırından yapılır.
CREATE TABLE idari_avanslar (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id         uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    avans_no           integer NOT NULL,
    aciklama           text NOT NULL,
    avans_tarihi       date NULL,
    tutar              numeric(18,2) NOT NULL CHECK (tutar > 0), -- avans ana parası (mahsup edilecek)
    kdv_pct            numeric(5,2) NOT NULL DEFAULT 0,
    stopaj_pct         numeric(5,2) NOT NULL DEFAULT 0,
    net_tutar          numeric(18,2) NOT NULL,                   -- tutar + KDV - stopaj
    kesinti_sekli      text NOT NULL CHECK (kesinti_sekli IN ('oran','taksit','sabit','tek','diger')),
    kesinti_orani      numeric(5,2) NULL,
    taksit_sayisi      integer NULL,
    taksit_tutari      numeric(18,2) NULL,
    kesinti_aciklamasi text NULL,
    fatura_no          text NULL,
    gelen_odeme_tarihi date NULL,
    created_by         uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    deleted_at         timestamptz NULL,
    row_version        integer NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX uq_idari_avans_no ON idari_avanslar (project_id, avans_no) WHERE deleted_at IS NULL;
