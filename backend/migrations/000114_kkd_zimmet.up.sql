-- Migration 000114 — KKD listesi ve zimmet kalemleri.
CREATE TABLE kkd_katalog (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ad               text NOT NULL,
    kategori         text NOT NULL DEFAULT 'Diğer',
    birim            text NOT NULL DEFAULT 'adet',
    standart         text NOT NULL DEFAULT '',
    varsayilan_deger numeric(18,2) NULL CHECK (varsayilan_deger > 0),
    aktif            boolean NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_kkd_ad ON kkd_katalog (lower(ad));

INSERT INTO kkd_katalog (ad, kategori, birim, standart) VALUES
    ('Baret',                         'Baş koruma',      'adet', 'EN 397'),
    ('Koruyucu gözlük',               'Göz ve yüz',      'adet', 'EN 166'),
    ('Yüz siperi',                    'Göz ve yüz',      'adet', 'EN 166'),
    ('Kaynak maskesi',                'Göz ve yüz',      'adet', 'EN 175'),
    ('Kulak tıkacı',                  'İşitme',          'çift', 'EN 352-2'),
    ('Kulaklık (manşon tipi)',        'İşitme',          'adet', 'EN 352-1'),
    ('Toz maskesi (FFP2)',            'Solunum',         'adet', 'EN 149'),
    ('Yarım yüz gaz maskesi',         'Solunum',         'adet', 'EN 140'),
    ('Mekanik iş eldiveni',           'El ve kol',       'çift', 'EN 388'),
    ('Kimyasal koruyucu eldiven',     'El ve kol',       'çift', 'EN 374'),
    ('Elektrikçi yalıtkan eldiven',   'El ve kol',       'çift', 'EN 60903'),
    ('Kaynakçı eldiveni',             'El ve kol',       'çift', 'EN 12477'),
    ('İş ayakkabısı (S3)',            'Ayak koruma',     'çift', 'EN ISO 20345'),
    ('İş çizmesi (S5)',               'Ayak koruma',     'çift', 'EN ISO 20345'),
    ('Reflektif yelek',               'Vücut',           'adet', 'EN ISO 20471'),
    ('İş elbisesi',                   'Vücut',           'takım', 'EN ISO 13688'),
    ('Yağmurluk',                     'Vücut',           'adet', 'EN 343'),
    ('Kışlık mont',                   'Vücut',           'adet', 'EN 342'),
    ('Paraşüt tipi emniyet kemeri',   'Yüksekte çalışma','adet', 'EN 361'),
    ('Şok emicili lanyard',           'Yüksekte çalışma','adet', 'EN 355'),
    ('Geri sarmalı düşüş durdurucu',  'Yüksekte çalışma','adet', 'EN 360');

CREATE TABLE zimmet_kalemleri (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tutanak_id   uuid NOT NULL REFERENCES saha_tutanaklari (id) ON DELETE CASCADE,
    sira         integer NOT NULL DEFAULT 0,
    kkd_id       uuid NULL REFERENCES kkd_katalog (id) ON DELETE SET NULL,
    depo_item_id uuid NULL REFERENCES site_warehouse_items (id) ON DELETE SET NULL,
    ad           text NOT NULL,
    miktar       numeric(15,3) NOT NULL CHECK (miktar > 0),
    birim        text NOT NULL DEFAULT 'adet',
    birim_deger  numeric(18,2) NOT NULL CHECK (birim_deger > 0),
    stok_dusuldu boolean NOT NULL DEFAULT false
);
CREATE INDEX idx_zimmet_kalem_tutanak ON zimmet_kalemleri (tutanak_id);
