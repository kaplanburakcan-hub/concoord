-- Yüklenici (müteahhit firma) — proje künyesinde zorunlu alan.
-- Mevcut kayıtlarda NULL kalır; yeni proje açılışında ve düzenlemede zorunludur.
ALTER TABLE projects ADD COLUMN IF NOT EXISTS contractor_name text NULL;
