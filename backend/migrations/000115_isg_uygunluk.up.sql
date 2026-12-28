-- Migration 000115 — İSG personel uygunluğu: göreve göre gereklilikler ve
-- kişi bazında belge/muayene kayıtları. KKD durumu zimmetten hesaplanır.
CREATE TABLE isg_gereklilikler (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tur          text NOT NULL CHECK (tur IN ('belge','muayene','kkd')),
    ad           text NOT NULL,
    kkd_id       uuid NULL REFERENCES kkd_katalog (id) ON DELETE CASCADE,
    gorevler     text[] NOT NULL DEFAULT '{}',   -- boş = tüm görevler
    gecerlilik_ay integer NULL CHECK (gecerlilik_ay > 0), -- NULL = süresiz
    aktif        boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK ((tur = 'kkd') = (kkd_id IS NOT NULL))
);
CREATE UNIQUE INDEX uq_isg_gereklilik_ad ON isg_gereklilikler (lower(ad));

-- Muayenede yalnız tarih ve sonuç tutulur (KVKK: tanı/bulgu girilmez).
CREATE TABLE isg_personel_kayitlari (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    personel_id   uuid NOT NULL REFERENCES project_personnel (id) ON DELETE CASCADE,
    gereklilik_id uuid NOT NULL REFERENCES isg_gereklilikler (id) ON DELETE CASCADE,
    tarih         date NOT NULL,
    bitis         date NULL,
    sonuc         text NULL CHECK (sonuc IN ('uygun','uygun_degil')),
    created_by    uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (personel_id, gereklilik_id, tarih),
    CHECK (bitis IS NULL OR bitis >= tarih)
);

INSERT INTO isg_gereklilikler (tur, ad, gecerlilik_ay) VALUES
    ('muayene', 'Sağlık muayenesi (işe giriş / periyodik)', 12),
    ('belge',   'Temel İSG eğitimi', 12);

INSERT INTO isg_gereklilikler (tur, ad, kkd_id)
SELECT 'kkd', ad, id FROM kkd_katalog
WHERE ad IN ('Baret', 'İş ayakkabısı (S3)', 'Reflektif yelek');
