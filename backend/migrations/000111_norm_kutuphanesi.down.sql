DROP TABLE manhour_poz_norms;
DELETE FROM manhour_norms WHERE source <> 'firma';
ALTER TABLE manhour_norms DROP COLUMN source, DROP COLUMN poz_no, DROP COLUMN created_by;
