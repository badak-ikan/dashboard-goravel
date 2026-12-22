package migrations

import (
	"goravel/app/facades"
)

type M20261218000002AddMasterLimbahRole struct{}

// Signature The unique signature for the migration.
func (r *M20261218000002AddMasterLimbahRole) Signature() string {
	return "20261218000002_add_master_limbah_role"
}

// Up Run the migrations.
// Menambahkan role "Master Limbah" (pengelola menu Master Limbah).
func (r *M20261218000002AddMasterLimbahRole) Up() error {
	_, err := facades.Orm().Query().Exec(`INSERT INTO roles (name, created_at, updated_at) VALUES ('Master Limbah', NOW(), NOW()) ON CONFLICT DO NOTHING`)
	return err
}

// Down Reverse the migrations.
func (r *M20261218000002AddMasterLimbahRole) Down() error {
	_, err := facades.Orm().Query().Exec(`DELETE FROM roles WHERE name = 'Master Limbah' AND NOT EXISTS (SELECT 1 FROM users WHERE role = 'Master Limbah')`)
	return err
}
