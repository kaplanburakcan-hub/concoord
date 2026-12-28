-- Migration 000116 — Endirekt giderler: proje bazında kalem listesi (planlanan
-- adet × süre × birim fiyat) ve kalemlere işlenen gerçekleşen giderler.
CREATE TABLE endirekt_kalemleri (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    kategori     text NOT NULL,
    bolum        text NOT NULL DEFAULT '',
    ad           text NOT NULL,
    birim        text NOT NULL DEFAULT 'adet',
    miktar       numeric(15,3) NULL CHECK (miktar >= 0),
    sure         numeric(9,2)  NULL CHECK (sure >= 0),        -- ay; boş = tek sefer
    birim_fiyat  numeric(18,2) NULL CHECK (birim_fiyat >= 0), -- KDV hariç
    sira         integer NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_endirekt_kalem ON endirekt_kalemleri (project_id, kategori, lower(bolum), lower(ad));

CREATE TABLE endirekt_giderleri (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kalem_id     uuid NOT NULL REFERENCES endirekt_kalemleri (id) ON DELETE RESTRICT,
    tarih        date NOT NULL,
    tutar        numeric(18,2) NOT NULL CHECK (tutar > 0),
    tedarikci    text NOT NULL DEFAULT '',
    fatura_no    text NOT NULL DEFAULT '',
    aciklama     text NOT NULL DEFAULT '',
    odeme_tarihi date NULL,  -- doluysa nakit akışa çıkış olarak yazılır
    created_by   uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_endirekt_gider_kalem ON endirekt_giderleri (kalem_id);
