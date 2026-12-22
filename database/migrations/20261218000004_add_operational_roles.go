package migrations

import (
	"goravel/app/facades"
)

type M20261218000004AddOperationalRoles struct{}

// Signature The unique signature for the migration.
func (r *M20261218000004AddOperationalRoles) Signature() string {
	return "20261218000004_add_operational_roles"
}

// Up Run the migrations.
// Menambahkan role Operasional, Administrasi Dokumen, dan Viewer.
func (r *M20261218000004AddOperationalRoles) Up() error {
	q := facades.Orm().Query()
	for _, name := range []string{"Operasional", "Administrasi Dokumen", "Viewer"} {
		if _, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at) VALUES (?, NOW(), NOW()) ON CONFLICT DO NOTHING`, name); err != nil {
			return err
		}
	}
	return nil
}

// Down Reverse the migrations.
func (r *M20261218000004AddOperationalRoles) Down() error {
	_, err := facades.Orm().Query().Exec(`DELETE FROM roles WHERE name IN ('Operasional', 'Administrasi Dokumen', 'Viewer')
		AND NOT EXISTS (SELECT 1 FROM users WHERE users.role = roles.name)`)
	return err
}
