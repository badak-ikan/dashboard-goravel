package migrations

import (
	"goravel/app/facades"
)

type M20261218000008AddMarketingRole struct{}

// Signature The unique signature for the migration.
func (r *M20261218000008AddMarketingRole) Signature() string {
	return "20261218000008_add_marketing_role"
}

// Up Run the migrations.
// Menambahkan role Marketing (membuat dan mereset akun Customer).
func (r *M20261218000008AddMarketingRole) Up() error {
	_, err := facades.Orm().Query().Exec(`INSERT INTO roles (name, created_at, updated_at) SELECT 'Marketing', NOW(), NOW() WHERE NOT EXISTS (SELECT 1 FROM roles WHERE name = 'Marketing')`)
	return err
}

// Down Reverse the migrations.
func (r *M20261218000008AddMarketingRole) Down() error {
	_, err := facades.Orm().Query().Exec(`DELETE FROM roles WHERE name = 'Marketing' AND NOT EXISTS (SELECT 1 FROM users WHERE users.role = 'Marketing')`)
	return err
}
