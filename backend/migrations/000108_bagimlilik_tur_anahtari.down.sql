-- Geri alma: aynı çift için birden fazla tür kayıtlıysa birincil anahtar çakışır.
ALTER TABLE schedule_dependencies DROP CONSTRAINT schedule_dependencies_pkey;
ALTER TABLE schedule_dependencies ADD PRIMARY KEY (predecessor_id, successor_id);
