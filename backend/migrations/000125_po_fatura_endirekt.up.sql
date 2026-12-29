-- Sipariş faturaları: fatura girildiğinde, sipariş bir endirekt kaleme bağlıysa
-- tutar o kalemin gerçekleşenine işler. Nakit çıkışı sipariş ödeme planından
-- gelir; fatura cash_events'e yazılmaz.
ALTER TABLE purchase_orders
    ADD COLUMN endirekt_kalem_id uuid NULL REFERENCES endirekt_kalemleri (id) ON DELETE SET NULL;
CREATE INDEX idx_po_endirekt_kalem ON purchase_orders (endirekt_kalem_id) WHERE endirekt_kalem_id IS NOT NULL;

CREATE TABLE po_faturalari (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    po_id      uuid NOT NULL REFERENCES purchase_orders (id) ON DELETE CASCADE,
    fatura_no  text NOT NULL,
    tarih      date NOT NULL,
    tutar      numeric(14,2) NOT NULL CHECK (tutar > 0),   -- TL, KDV hariç
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (po_id, fatura_no)
);
