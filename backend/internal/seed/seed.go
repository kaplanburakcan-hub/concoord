// Package seed — idempotent seed mekanizması.
//
// Her seed adımı bir kez çalışır; uygulananlar seed_history tablosuna yazılır.
// Faz 1: izin sözlüğü + 7 rol + rol varsayılanları + bootstrap admin.
// İzin/rol verisi TEK KAYNAK: internal/rbac (seed onu DB'ye yansıtır).
package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/rbac"
)

// Options — seed davranışını dışarıdan besleyen girdiler (config'ten gelir).
type Options struct {
	AdminEmail    string
	AdminPassword string // boşsa rastgele üretilir ve loglanır (yalnızca dev)
}

type Step struct {
	Name string
	Run  func(ctx context.Context, tx pgx.Tx, opts Options, log *slog.Logger) error
}

// registry — sıralı seed adımları. Yeni faz = yeni adım(lar); eskiler değişmez.
// (İzin sözlüğü ileride büyürse yeni bir "sync" adımı eklenir; upsert kullanılır.)
var registry = []Step{
	{Name: "0001_ornek_kontrol", Run: stepHealthCheck},
	{Name: "0002_izin_sozlugu", Run: stepPermissions},
	{Name: "0003_roller", Run: stepRoles},
	{Name: "0004_rol_izinleri", Run: stepRolePermissions},
	{Name: "0005_bootstrap_admin", Run: stepBootstrapAdmin},
	// Faz 2: sözlük büyüdü (projects.create/delete). Upsert idempotent olduğundan
	// mevcut kurulumlar bu adımla yeni izinleri ve rol bağlarını alır.
	{Name: "0006_faz2_izin_sync", Run: stepFaz2PermSync},
	// Faz 6: SiteManager rolü eklendi; SiteEngineer'dan reports.generate_weekly kaldırıldı.
	{Name: "0007_site_manager_rol", Run: stepSiteManager},
	// Faz 27: Yazışmalar (Gelen/Giden Evrak) — correspondence.* izinleri eklendi.
	{Name: "0008_yazismalar_izin_sync", Run: stepFaz2PermSync},
	// Nakit Akış Faz C: payments.approve_plan_change izni eklendi.
	{Name: "0009_nakit_akis_faz_c_izin_sync", Run: stepFaz2PermSync},
	// Makine/Ekipman/Araç Envanteri Faz B: equipment.approve_transfer izni eklendi.
	{Name: "0010_ekipman_transfer_izin_sync", Run: stepFaz2PermSync},
	// Blok 2 Aşama 2 — PDKS/GPS Puantaj: attendance.* izinleri eklendi.
	{Name: "0011_pdks_puantaj_izin_sync", Run: stepFaz2PermSync},
	// Blok 2 Aşama 1 — İş Programı (WBS/Gantt): schedule.* izinleri eklendi.
	{Name: "0012_is_programi_izin_sync", Run: stepFaz2PermSync},
	// Ana Sözleşme düzenleme yetkisi projects.edit'ten ayrıldı: contracts.edit_main
	// eklendi (varsayılan olarak yalnızca Admin alır, ProjectManager artık düzenleyemez).
	{Name: "0013_ana_sozlesme_izin_sync", Run: stepFaz2PermSync},
	// Hakedişe esas oranlar: progress_payments.edit_rates eklendi (ProjectManager + Admin).
	{Name: "0014_hakedis_oran_izin_sync", Run: stepFaz2PermSync},
	// Plan adımları PR'ı (#1) yeni izinler getirdi (calendar.subscribe, risks.*, changes.*
	// vb.) ama senkron adımı eklememişti: canlıda rollere ve admin'e bağlanmıyorlardı.
	{Name: "0015_plan_adimlari_izin_sync", Run: stepFaz2PermSync},
	// Plan adımları (risk, değişiklik, karar, NCR, EOT, takvim, bütçe izinleri) ve
	// Müşavir rolü: mevcut kurulumlara da yansıtılır (idempotent senkron).
	{Name: "0015_plan_adimlari_izin_ve_musavir_sync", Run: stepPlanVeMusavirSync},
	// Taşeron temsilcisi: uygunsuzluk ve bulgu görünümü (E14) izinlerinin senkronu.
	{Name: "0016_taseron_gorunumu_izin_sync", Run: stepFaz2PermSync},
	// İşveren (Client) salt okunur görünüm izinleri (E14, sahip görünümü).
	{Name: "0017_sahip_gorunumu_izin_sync", Run: stepFaz2PermSync},
	// Personel İSG eksik listesi: ohs.view_personnel (müşteri rolü hariç).
	{Name: "0018_isg_personel_izin_sync", Run: stepFaz2PermSync},
	// Proje Bütçesi müşteri rolüne kapatıldı: budget.view_summary.
	{Name: "0019_butce_sayfasi_izin_sync", Run: stepFaz2PermSync},
	// Uygulama iş programı müşteri rolüne kapalı: schedule.view_uygulama.
	{Name: "0020_uygulama_programi_izin_sync", Run: stepFaz2PermSync},
}

// stepFaz2PermSync — izin sözlüğünü ve rol varsayılanlarını yeniden senkronlar.
// Ayrıca mevcut kurulumlarda bootstrap admin'e yeni izinleri global GRANT olarak
// ekler (fresh install'da 0005 zaten yapar; bu adım idempotenttir).
func stepFaz2PermSync(ctx context.Context, tx pgx.Tx, opts Options, log *slog.Logger) error {
	if err := stepPermissions(ctx, tx, opts, log); err != nil {
		return err
	}
	if err := stepRolePermissions(ctx, tx, opts, log); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO user_permissions (user_id, project_id, permission_id, effect)
		SELECT u.id, NULL, p.id, 'GRANT'
		FROM users u, permissions p
		WHERE u.email=$1 AND u.deleted_at IS NULL
		ON CONFLICT DO NOTHING`, opts.AdminEmail)
	return err
}

// stepSiteManager — SiteManager rolünü upsert eder, varsayılan izinlerini bağlar
// ve SiteEngineer'dan reports.generate_weekly iznini kaldırır.
func stepSiteManager(ctx context.Context, tx pgx.Tx, opts Options, log *slog.Logger) error {
	// Rolleri ve rol-izin bağlarını yeniden senkronla (idempotent upsert).
	if err := stepRoles(ctx, tx, opts, log); err != nil {
		return err
	}
	if err := stepRolePermissions(ctx, tx, opts, log); err != nil {
		return err
	}
	// SiteEngineer'dan reports.generate_weekly varsayılan iznini kaldır.
	_, err := tx.Exec(ctx, `
		DELETE FROM role_permissions
		WHERE role_id    = (SELECT id FROM roles WHERE code='SiteEngineer')
		  AND permission_id = (SELECT id FROM permissions WHERE code='reports.generate_weekly')`)
	return err
}

func stepHealthCheck(ctx context.Context, tx pgx.Tx, _ Options, _ *slog.Logger) error {
	_, err := tx.Exec(ctx, `SELECT 1`)
	return err
}

// stepPermissions — izin sözlüğünü upsert eder (idempotent).
func stepPermissions(ctx context.Context, tx pgx.Tx, _ Options, _ *slog.Logger) error {
	for _, p := range rbac.AllPermissions {
		if _, err := tx.Exec(ctx, `
			INSERT INTO permissions (code, module, action, description)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (code) DO UPDATE
			  SET module=EXCLUDED.module, action=EXCLUDED.action, description=EXCLUDED.description`,
			p.Code(), p.Module, p.Action, p.Description); err != nil {
			return fmt.Errorf("izin %s: %w", p.Code(), err)
		}
	}
	return nil
}

// stepRoles — 7 sistem rolünü upsert eder.
func stepRoles(ctx context.Context, tx pgx.Tx, _ Options, _ *slog.Logger) error {
	for _, r := range rbac.Roles {
		if _, err := tx.Exec(ctx, `
			INSERT INTO roles (code, name) VALUES ($1,$2)
			ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name`,
			r.Code, r.Name); err != nil {
			return fmt.Errorf("rol %s: %w", r.Code, err)
		}
	}
	return nil
}

// stepRolePermissions — rol varsayılanlarını bağlar (code join ile).
func stepRolePermissions(ctx context.Context, tx pgx.Tx, _ Options, _ *slog.Logger) error {
	for _, r := range rbac.Roles {
		for _, code := range rbac.RoleDefaults(r.Code) {
			if _, err := tx.Exec(ctx, `
				INSERT INTO role_permissions (role_id, permission_id)
				SELECT ro.id, pe.id FROM roles ro, permissions pe
				WHERE ro.code=$1 AND pe.code=$2
				ON CONFLICT DO NOTHING`,
				r.Code, code); err != nil {
				return fmt.Errorf("rol_izin %s/%s: %w", r.Code, code, err)
			}
		}
	}
	return nil
}

// stepBootstrapAdmin — ilk platform yöneticisini oluşturur ve tüm izinleri
// GLOBAL GRANT (project_id NULL) olarak verir → proje bağımsız superadmin.
// Sonraki adminler matris ekranından ya da proje rolüyle yetkilendirilir.
func stepBootstrapAdmin(ctx context.Context, tx pgx.Tx, opts Options, log *slog.Logger) error {
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE email=$1 AND deleted_at IS NULL)`,
		opts.AdminEmail).Scan(&exists); err != nil {
		return err
	}
	if exists {
		log.Info("bootstrap admin zaten mevcut", "email", opts.AdminEmail)
		return nil
	}

	pw := opts.AdminPassword
	generated := false
	if pw == "" {
		p, err := auth.NewOpaqueToken()
		if err != nil {
			return err
		}
		pw = p[:20]
		generated = true
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}

	var uid string
	if err := tx.QueryRow(ctx, `
		INSERT INTO users (email, username, password_hash, full_name, is_active)
		VALUES ($1,'admin',$2,'Sistem Yöneticisi', true)
		RETURNING id`, opts.AdminEmail, hash).Scan(&uid); err != nil {
		return fmt.Errorf("admin kullanıcı: %w", err)
	}

	// Tüm izinler için global GRANT.
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_permissions (user_id, project_id, permission_id, effect)
		SELECT $1, NULL, id, 'GRANT' FROM permissions
		ON CONFLICT DO NOTHING`, uid); err != nil {
		return fmt.Errorf("admin izinleri: %w", err)
	}

	if generated {
		log.Warn("BOOTSTRAP ADMIN PAROLASI ÜRETİLDİ — güvenli yerde saklayın ve değiştirin",
			"email", opts.AdminEmail, "password", pw)
	} else {
		log.Info("bootstrap admin oluşturuldu", "email", opts.AdminEmail)
	}
	return nil
}

// Apply — kayıtlı adımları idempotent uygular.
func Apply(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, opts Options) error {
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS seed_history (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("seed_history oluşturulamadı: %w", err)
	}

	for _, s := range registry {
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM seed_history WHERE name=$1)`, s.Name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			log.Info("seed atlandı (uygulanmış)", "step", s.Name)
			continue
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if err := s.Run(ctx, tx, opts, log); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("seed %s: %w", s.Name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO seed_history(name) VALUES ($1)`, s.Name); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		log.Info("seed uygulandı", "step", s.Name)
	}
	return nil
}

// stepPlanVeMusavirSync — yeni rol (Müşavir) ve plan adımlarının izinlerini mevcut
// kurulumlara yansıtır: önce roller, sonra izinler ve rol-izin bağları.
func stepPlanVeMusavirSync(ctx context.Context, tx pgx.Tx, opts Options, log *slog.Logger) error {
	if err := stepRoles(ctx, tx, opts, log); err != nil {
		return err
	}
	return stepFaz2PermSync(ctx, tx, opts, log)
}
