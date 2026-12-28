-- Kiralık makine maliyeti endirekt "gerçekleşen"e işler.
ALTER TABLE project_machines
    ADD COLUMN endirekt_kalem_id uuid NULL REFERENCES endirekt_kalemleri (id) ON DELETE SET NULL,
    ADD COLUMN kira_baslangic date NULL,  -- boşsa teslim / iş başı / atama tarihi
    ADD COLUMN kira_bitis date NULL;      -- iade; boşsa atamanın ayrılma tarihi
-- Kira anlaşması geçmişi: ücret değişikliği geçmiş dönemi değiştirmez.
CREATE TABLE makine_kiralari (
    atama_id      uuid NOT NULL REFERENCES project_machines (id) ON DELETE CASCADE,
    gecerli_tarih date NOT NULL,
    tip           text NOT NULL CHECK (tip IN ('aylik','gunluk')),
    ucret         numeric(14,2) NOT NULL CHECK (ucret >= 0),
    created_by    uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (atama_id, gecerli_tarih)
);
-- Kira faturası, kapsadığı günlerin hesaplanan kirasının yerine geçer.
CREATE TABLE makine_kira_faturalari (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    atama_id     uuid NOT NULL REFERENCES project_machines (id) ON DELETE CASCADE,
    donem_bas    date NOT NULL,
    donem_bit    date NOT NULL,
    tutar        numeric(14,2) NOT NULL CHECK (tutar > 0),
    fatura_no    text NOT NULL DEFAULT '',
    odeme_tarihi date NULL,
    created_by   uuid NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (donem_bit >= donem_bas)
);
CREATE INDEX idx_makine_kira_faturalari_atama ON makine_kira_faturalari (atama_id);
-- Atama silinince zincirleme giden faturanın nakit satırı da silinsin.
CREATE FUNCTION kira_faturasi_nakit_sil() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM cash_events WHERE source_entity = 'makine_kira_faturasi' AND source_id = OLD.id;
    RETURN OLD;
END $$;
CREATE TRIGGER trg_kira_faturasi_nakit_sil AFTER DELETE ON makine_kira_faturalari
    FOR EACH ROW EXECUTE FUNCTION kira_faturasi_nakit_sil();
