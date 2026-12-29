-- Taşeronun endirekt kaleme atanması: atama, taşeronun hakedişinde kullanılacak
-- bir work_items pozu açar. Kalemin gerçekleşeni o pozun kesinleşen hakediş
-- tutarıdır; atama tek başına gider yazmaz.
CREATE TABLE endirekt_taseron (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kalem_id     uuid NOT NULL REFERENCES endirekt_kalemleri (id) ON DELETE RESTRICT,
    work_item_id uuid NOT NULL UNIQUE REFERENCES work_items (id) ON DELETE CASCADE,
    created_by   uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_endirekt_taseron_kalem ON endirekt_taseron (kalem_id);
