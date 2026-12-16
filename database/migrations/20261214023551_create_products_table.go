package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"

	"goravel/app/facades"
)

type M20261214023551CreateProductsTable struct{}

// Signature The unique signature for the migration.
func (r *M20261214023551CreateProductsTable) Signature() string {
	return "20261214023551_create_products_table"
}

// Up Run the migrations.
func (r *M20261214023551CreateProductsTable) Up() error {
	if !facades.Schema().HasTable("products") {
		return facades.Schema().Create("products", func(table schema.Blueprint) {
			table.ID()
			table.String("name")
			table.Text("description")
			table.Integer("price")
			table.Integer("stock")
			table.TimestampsTz()
		})
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20261214023551CreateProductsTable) Down() error {
	return facades.Schema().DropIfExists("products")
}
