package migrations

import (
	"goravel/app/facades"
)

type M20261218000003AddTransportasiRole struct{}

// Signature The unique signature for the migration.
func (r *M20261218000003AddTransportasiRole) Signature() string {
	return "20261218000003_add_transportasi_role"
}

// Up Run the migrations.
// Menambahkan role "Transportasi" (pengelola data Transportasi).
func (r *M20261218000003AddTransportasiRole) Up() error {
	_, err := facades.Orm().Query().Exec(`INSERT INTO roles (name, created_at, updated_at) VALUES ('Transportasi', NOW(), NOW()) ON CONFLICT DO NOTHING`)
	return err
}

// Down Reverse the migrations.
func (r *M20261218000003AddTransportasiRole) Down() error {
	_, err := facades.Orm().Query().Exec(`DELETE FROM roles WHERE name = 'Transportasi' AND NOT EXISTS (SELECT 1 FROM users WHERE role = 'Transportasi')`)
	return err
}
