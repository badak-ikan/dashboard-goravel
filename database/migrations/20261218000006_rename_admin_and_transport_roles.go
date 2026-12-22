package migrations

import (
	"goravel/app/facades"
)

type M20261218000006RenameAdminAndTransportRoles struct{}

// Signature The unique signature for the migration.
func (r *M20261218000006RenameAdminAndTransportRoles) Signature() string {
	return "20261218000006_rename_admin_and_transport_roles"
}

// Up Run the migrations.
// Mengganti nama role "Administrator" menjadi "Admin IT Triatama" dan "Transportasi" menjadi "Transport",
// termasuk di akun yang memakainya. Role lama "transport" (huruf kecil) digabung ke "Transport".
func (r *M20261218000006RenameAdminAndTransportRoles) Up() error {
	q := facades.Orm().Query()
	pairs := [][2]string{{"Administrator", "Admin IT Triatama"}, {"Transportasi", "Transport"}}
	for _, p := range pairs {
		oldName, newName := p[0], p[1]
		if _, err := q.Exec(`UPDATE roles SET name = ?, updated_at = NOW() WHERE name = ? AND NOT EXISTS (SELECT 1 FROM roles WHERE name = ?)`, newName, oldName, newName); err != nil {
			return err
		}
		if _, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at) SELECT ?, NOW(), NOW() WHERE NOT EXISTS (SELECT 1 FROM roles WHERE name = ?)`, newName, newName); err != nil {
			return err
		}
		if _, err := q.Exec(`UPDATE users SET role = ? WHERE LOWER(role) = LOWER(?) AND role <> ?`, newName, oldName, newName); err != nil {
			return err
		}
		if _, err := q.Exec(`DELETE FROM roles WHERE LOWER(name) = LOWER(?) AND name <> ?`, oldName, newName); err != nil {
			return err
		}
	}
	return nil
}

// Down Reverse the migrations.
func (r *M20261218000006RenameAdminAndTransportRoles) Down() error {
	q := facades.Orm().Query()
	pairs := [][2]string{{"Admin IT Triatama", "Administrator"}, {"Transport", "Transportasi"}}
	for _, p := range pairs {
		if _, err := q.Exec(`UPDATE roles SET name = ? WHERE name = ?`, p[1], p[0]); err != nil {
			return err
		}
		if _, err := q.Exec(`UPDATE users SET role = ? WHERE role = ?`, p[1], p[0]); err != nil {
			return err
		}
	}
	return nil
}
