package migrations

import (
	"goravel/app/facades"
)

type M20261217000001CreateRolesTable struct{}

// Signature The unique signature for the migration.
func (r *M20261217000001CreateRolesTable) Signature() string {
	return "20261217000001_create_roles_table"
}

// Up Run the migrations.
// Membuat tabel roles dan mengisinya dari role yang sudah dipakai di tabel users.
func (r *M20261217000001CreateRolesTable) Up() error {
	q := facades.Orm().Query()

	if _, err := q.Exec(`CREATE TABLE IF NOT EXISTS roles (
		id BIGSERIAL PRIMARY KEY,
		name VARCHAR(50) NOT NULL,
		created_at TIMESTAMPTZ NULL,
		updated_at TIMESTAMPTZ NULL
	)`); err != nil {
		return err
	}

	// nama role tidak boleh kembar (huruf besar/kecil dianggap sama)
	if _, err := q.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS roles_name_lower_unique ON roles (LOWER(name))`); err != nil {
		return err
	}

	if _, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at) VALUES ('Administrator', NOW(), NOW()) ON CONFLICT DO NOTHING`); err != nil {
		return err
	}

	if _, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at)
		SELECT DISTINCT TRIM(role), NOW(), NOW() FROM users
		WHERE role IS NOT NULL AND TRIM(role) <> ''
		ON CONFLICT DO NOTHING`); err != nil {
		return err
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20261217000001CreateRolesTable) Down() error {
	_, err := facades.Orm().Query().Exec(`DROP TABLE IF EXISTS roles`)
	return err
}
