package migrations

import (
	"goravel/app/facades"
)

type M20261218000007RenameViewerToCustomer struct{}

// Signature The unique signature for the migration.
func (r *M20261218000007RenameViewerToCustomer) Signature() string {
	return "20261218000007_rename_viewer_to_customer"
}

// Up Run the migrations.
// Mengganti nama role "Viewer" menjadi "Customer", termasuk di akun yang memakainya.
func (r *M20261218000007RenameViewerToCustomer) Up() error {
	q := facades.Orm().Query()
	if _, err := q.Exec(`UPDATE roles SET name = 'Customer', updated_at = NOW() WHERE name = 'Viewer' AND NOT EXISTS (SELECT 1 FROM roles WHERE name = 'Customer')`); err != nil {
		return err
	}
	if _, err := q.Exec(`INSERT INTO roles (name, created_at, updated_at) SELECT 'Customer', NOW(), NOW() WHERE NOT EXISTS (SELECT 1 FROM roles WHERE name = 'Customer')`); err != nil {
		return err
	}
	if _, err := q.Exec(`UPDATE users SET role = 'Customer' WHERE role = 'Viewer'`); err != nil {
		return err
	}
	_, err := q.Exec(`DELETE FROM roles WHERE name = 'Viewer'`)
	return err
}

// Down Reverse the migrations.
func (r *M20261218000007RenameViewerToCustomer) Down() error {
	q := facades.Orm().Query()
	if _, err := q.Exec(`UPDATE roles SET name = 'Viewer' WHERE name = 'Customer'`); err != nil {
		return err
	}
	_, err := q.Exec(`UPDATE users SET role = 'Viewer' WHERE role = 'Customer'`)
	return err
}
