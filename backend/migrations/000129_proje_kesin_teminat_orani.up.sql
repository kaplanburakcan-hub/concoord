-- Proje künyesine kesin teminat oranı (%). Zorunluluk API katmanında
-- (projects.ValidateKesinTeminatOrani) uygulanır; mevcut kayıtlar NULL kalır
-- ve kullanıcı bir sonraki künye kaydında oranı girmek zorundadır.
ALTER TABLE projects
    ADD COLUMN IF NOT EXISTS kesin_teminat_orani NUMERIC(6,2);
ALTER TABLE projects
    ADD CONSTRAINT projects_kesin_teminat_orani_aralik
    CHECK (kesin_teminat_orani IS NULL OR (kesin_teminat_orani > 0 AND kesin_teminat_orani <= 100));
