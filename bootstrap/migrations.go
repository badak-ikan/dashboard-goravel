package bootstrap

import (
	"github.com/goravel/framework/contracts/database/schema"
	"goravel/database/migrations"
)

func Migrations() []schema.Migration {
	return []schema.Migration{
		&migrations.M20210101000001CreateJobsTable{},
		&migrations.M20261214023551CreateProductsTable{},
		&migrations.M20261217000001CreateRolesTable{},
		&migrations.M20261218000001CreateWasteMastersTable{},
		&migrations.M20261218000002AddMasterLimbahRole{},
		&migrations.M20261218000003AddTransportasiRole{},
		&migrations.M20261218000004AddOperationalRoles{},
		&migrations.M20261218000005AddRoleLockAndDirektur{},
		&migrations.M20261218000006RenameAdminAndTransportRoles{},
		&migrations.M20261218000007RenameViewerToCustomer{},
		&migrations.M20261218000008AddMarketingRole{},
	}
}
