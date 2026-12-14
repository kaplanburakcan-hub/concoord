package projects

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// syncMainContractAmount — künyedeki Sözleşme Bedeli ile Ana Sözleşme kaydının
// götürü bedelini eşitler (project_main_contracts.sozlesme_bedeli). Tutar nil
// ise hiçbir şey yapılmaz: boş künye değeri Ana Sözleşme'yi boş satıra çevirmez.
// Kayıt yoksa minimal bir Ana Sözleşme satırı açılır; diğer alanlar varsayılanında
// kalır. Para birimi projeninkine eşitlenir.
func syncMainContractAmount(ctx context.Context, tx pgx.Tx, pid uuid.UUID, amount *float64, currency string, uid uuid.UUID) error {
	if amount == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO project_main_contracts (project_id, sozlesme_bedeli, sozlesme_para_birimi, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (project_id) DO UPDATE SET
			sozlesme_bedeli      = EXCLUDED.sozlesme_bedeli,
			sozlesme_para_birimi = EXCLUDED.sozlesme_para_birimi,
			updated_by           = EXCLUDED.updated_by,
			updated_at           = NOW()`,
		pid, *amount, currency, uid)
	return err
}
