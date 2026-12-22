-- Firma kayıtları alt kırılıma bağlı olamaz (kişi kayıtlarının özelliğidir).
-- Önceki sürümde firma kayıtları alt kırılım (ör. Proje Yönetim Personeli) ile
-- kaydedilebiliyordu; bu bağları temizle.
UPDATE project_stakeholders SET alt_kirilim_id = NULL
WHERE tip = 'firma' AND alt_kirilim_id IS NOT NULL;
