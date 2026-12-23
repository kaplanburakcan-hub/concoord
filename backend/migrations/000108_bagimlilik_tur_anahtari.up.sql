-- Aynı öncül-ardıl çifti için birden fazla bağlantı türü (ör. SS ve FF birlikte)
-- geçerli olabilir. Birincil anahtar bağlantı türünü de kapsar.
ALTER TABLE schedule_dependencies DROP CONSTRAINT schedule_dependencies_pkey;
ALTER TABLE schedule_dependencies ADD PRIMARY KEY (predecessor_id, successor_id, dep_type);
