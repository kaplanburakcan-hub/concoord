-- İş programı Excel içe aktarma alanları (R4 biçimi). Hepsi isteğe bağlıdır:
-- mevcut kayıtlar ve elle girilen kalemler değişmez, yeni alanlar NULL kalır.
--
-- schedule_items: kaynak kod (R4 "Kod" sütunu), faaliyet tipi/ekip, miktar ve
-- birim, baz verim, ekip büyüklüğü, süre, planlanan tarihler.
ALTER TABLE schedule_items
    ADD COLUMN IF NOT EXISTS source_code       text,
    ADD COLUMN IF NOT EXISTS activity_type     text,
    ADD COLUMN IF NOT EXISTS team              text,
    ADD COLUMN IF NOT EXISTS quantity          numeric(14,3),
    ADD COLUMN IF NOT EXISTS unit              text,
    ADD COLUMN IF NOT EXISTS base_productivity numeric(12,4),
    ADD COLUMN IF NOT EXISTS crew_size         integer CHECK (crew_size IS NULL OR crew_size >= 0),
    ADD COLUMN IF NOT EXISTS duration_days     integer CHECK (duration_days IS NULL OR duration_days >= 0),
    ADD COLUMN IF NOT EXISTS planned_start     date,
    ADD COLUMN IF NOT EXISTS planned_finish    date;

-- schedule_dependencies: yüzde gecikme (öncül süresinin %'si; lag_days yerine
-- hesaplanır) ve bağlantı türü (mantık / kaynak sırası). Mevcut satırlar 'logic'.
ALTER TABLE schedule_dependencies
    ADD COLUMN IF NOT EXISTS lag_percent numeric(7,2),
    ADD COLUMN IF NOT EXISTS link_kind   text NOT NULL DEFAULT 'logic'
        CHECK (link_kind IN ('logic','resource'));
