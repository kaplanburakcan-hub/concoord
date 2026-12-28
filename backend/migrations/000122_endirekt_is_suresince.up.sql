-- Endirekt kalemde "iş süresince": süre elle girilmez, işin süresinden gelir.
ALTER TABLE endirekt_kalemleri ADD COLUMN is_suresince boolean NOT NULL DEFAULT false;
-- Aylık nitelikteki başlıklarda henüz tutar oluşmamış kalemlerde varsayılan açık.
-- Tutarı girilmiş kalemlere dokunulmaz (planlanan değişmesin).
UPDATE endirekt_kalemleri SET is_suresince = true
WHERE kategori IN ('proje_personel','dolayli_personel','arac_makine','santiye_genel','konaklama','merkez')
  AND sure IS NULL
  AND (birim_fiyat IS NULL OR COALESCE(miktar,0) = 0);
