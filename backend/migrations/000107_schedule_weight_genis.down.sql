-- Geri alma: değerler numeric(12,4) sınırına sığmıyorsa başarısız olur.
ALTER TABLE schedule_items ALTER COLUMN weight TYPE numeric(12,4);
