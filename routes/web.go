package routes

import (
	"goravel/app/facades"
	"goravel/app/http/controllers"
)

func Web() {
	web := controllers.NewWebController()
	facades.Route().Get("/", web.Dashboard)
	facades.Route().Get("/stok", web.Stok)
	facades.Route().Get("/gudang", web.Gudang)
	facades.Route().Get("/transportasi", web.Transportasi)
	facades.Route().Get("/mutasi", web.Mutasi)
	facades.Route().Get("/dokumen", web.Dokumen)
	facades.Route().Static("public", "./public")

	userController := controllers.NewUserController()
	facades.Route().Get("/users", userController.Index)

	productController := controllers.NewProductController()
	facades.Route().Get("/products", productController.Index)
	facades.Route().Post("/products", productController.Store)
	facades.Route().Get("/products/{id}", productController.Show)
	facades.Route().Put("/products/{id}", productController.Update)
	facades.Route().Delete("/products/{id}", productController.Destroy)
}
