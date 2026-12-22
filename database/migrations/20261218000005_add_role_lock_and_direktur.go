package migrations

import (
	"goravel/app/facades"
)

type M20261218000005AddRoleLockAndDirektur struct{}

// Signature The unique signature for the migration.
func (r *M20261218000005AddRoleLockAndDirektur) Signature() string {
	return "20261218000005_add_role_lock_and_direktur"
}

// Up Run the migrations.
// Menambah kolom locked pada roles (kunci role oleh Administrator) dan role Direktur.
func (r *M20261218000005AddRoleLockAndDirektur) Up() error {
	q := facades.Orm().Query()
	if _, err := q.Exec(`ALTER TABLE roles ADD COLUMN IF NOT EXISTS locked BOOLEAN NOT NULL DEFAULT FALSE`); err != nil {
		return err
	}
	_, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at) VALUES ('Direktur', NOW(), NOW()) ON CONFLICT DO NOTHING`)
	return err
}

// Down Reverse the migrations.
func (r *M20261218000005AddRoleLockAndDirektur) Down() error {
	q := facades.Orm().Query()
	if _, err := q.Exec(`DELETE FROM roles WHERE name = 'Direktur' AND NOT EXISTS (SELECT 1 FROM users WHERE users.role = 'Direktur')`); err != nil {
		return err
	}
	_, err := q.Exec(`ALTER TABLE roles DROP COLUMN IF EXISTS locked`)
	return err
}
