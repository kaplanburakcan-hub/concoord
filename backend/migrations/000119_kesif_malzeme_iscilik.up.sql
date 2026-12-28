-- Keşif kaleminde malzeme ve işçilik birim fiyatı ayrı girilebilir (boşsa
-- ayrılmamış). birim_fiyat toplam olarak kalır.
ALTER TABLE project_survey_items
    ADD COLUMN malzeme_birim_fiyat numeric(20,2) CHECK (malzeme_birim_fiyat >= 0),
    ADD COLUMN iscilik_birim_fiyat numeric(20,2) CHECK (iscilik_birim_fiyat >= 0);

-- İşçiliği kendi ekibimiz yapıyorsa tanımlanan ekipler.
CREATE TABLE project_crews (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX project_crews_name_key ON project_crews (project_id, lower(name));

-- Malzeme ve işçiliğin AYRI atamaları. İkisini birlikte veren tek anlaşma
-- eskisi gibi project_survey_items.work_item_id üzerindedir.
CREATE TABLE survey_assignments (
    id             uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    survey_item_id uuid          NOT NULL REFERENCES project_survey_items(id) ON DELETE CASCADE,
    component      text          NOT NULL CHECK (component IN ('malzeme','iscilik')),
    source         text          NOT NULL CHECK (source IN ('taseron','tedarikci','stok','ekip')),
    work_item_id   uuid          REFERENCES work_items(id) ON DELETE CASCADE,
    tedarikci_id   uuid          REFERENCES tedarikciler(id) ON DELETE RESTRICT,
    stock_item_id  uuid          REFERENCES site_warehouse_items(id) ON DELETE SET NULL,
    crew_id        uuid          REFERENCES project_crews(id) ON DELETE RESTRICT,
    unit_price     numeric(20,2) CHECK (unit_price >= 0),
    created_by     uuid          REFERENCES users(id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now(),
    UNIQUE (survey_item_id, component),
    CHECK (component = 'malzeme' OR source IN ('taseron','ekip')),
    CHECK (component = 'iscilik' OR source IN ('taseron','tedarikci','stok')),
    CHECK ((source = 'taseron') = (work_item_id IS NOT NULL)),
    CHECK ((source = 'tedarikci') = (tedarikci_id IS NOT NULL)),
    CHECK ((source = 'ekip') = (crew_id IS NOT NULL))
);
CREATE INDEX idx_survey_assignments_work_item ON survey_assignments (work_item_id);
