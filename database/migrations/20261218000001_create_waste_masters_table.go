package migrations

import (
	"goravel/app/facades"
)

type M20261218000001CreateWasteMastersTable struct{}

// Signature The unique signature for the migration.
func (r *M20261218000001CreateWasteMastersTable) Signature() string {
	return "20261218000001_create_waste_masters_table"
}

// Up Run the migrations.
// Membuat tabel master jenis limbah, lalu mengisinya dari jenis limbah yang
// sudah ada di tabel waste_stocks (jika tabel itu ada).
func (r *M20261218000001CreateWasteMastersTable) Up() error {
	q := facades.Orm().Query()

	if _, err := q.Exec(`CREATE TABLE IF NOT EXISTS waste_masters (
		id BIGSERIAL PRIMARY KEY,
		kode VARCHAR(30) NOT NULL,
		nama VARCHAR(150) NOT NULL,
		kategori VARCHAR(20) NOT NULL,
		kode_b3 VARCHAR(30) NULL,
		karakteristik VARCHAR(50) NULL,
		wujud VARCHAR(20) NULL,
		sumber VARCHAR(150) NULL,
		keterangan TEXT NULL,
		status VARCHAR(20) NOT NULL DEFAULT 'Aktif',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return err
	}

	// kode master tidak boleh kembar (huruf besar/kecil dianggap sama)
	if _, err := q.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS waste_masters_kode_lower_unique ON waste_masters (LOWER(kode))`); err != nil {
		return err
	}

	// isi awal dari jenis limbah yang sudah tercatat di stok
	if _, err := q.Exec(`DO $$
	BEGIN
		IF to_regclass('public.waste_stocks') IS NOT NULL THEN
			INSERT INTO waste_masters (kode, nama, kategori, status)
			SELECT 'LM-' || LPAD(CAST(ROW_NUMBER() OVER (ORDER BY t.jenis) AS TEXT), 3, '0'), t.jenis, t.kategori, 'Aktif'
			FROM (
				SELECT MIN(TRIM(jenis)) AS jenis, MIN(kategori) AS kategori FROM waste_stocks
				WHERE jenis IS NOT NULL AND TRIM(jenis) <> ''
				GROUP BY LOWER(TRIM(jenis))
			) t
			ON CONFLICT DO NOTHING;
		END IF;
	END $$`); err != nil {
		return err
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20261218000001CreateWasteMastersTable) Down() error {
	_, err := facades.Orm().Query().Exec(`DROP TABLE IF EXISTS waste_masters`)
	return err
}
