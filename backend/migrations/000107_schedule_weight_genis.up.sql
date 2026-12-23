-- Ağırlık sütunu: gerçek projelerde bir faz/kalem maliyeti 10^8 TL sınırını aşabiliyor
-- (ör. ASELSAN AKM Faz-6 kalıp/perde fazı ~162 mn TL). numeric(12,4) → numeric(18,4):
-- yalnızca genişletme, veri kaybı yok.
ALTER TABLE schedule_items ALTER COLUMN weight TYPE numeric(18,4);
