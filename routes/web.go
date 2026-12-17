package routes

import (
	"goravel/app/facades"
	"goravel/app/http/controllers"
)

func Web() {
	web := controllers.NewWebController()
	auth := controllers.NewAuthController()
	guard := controllers.Guard

	// login dan logout
	facades.Route().Get("/login", auth.Show)
	facades.Route().Post("/login", auth.Login)
	facades.Route().Get("/logout", auth.Logout)
	facades.Route().Post("/logout", auth.Logout)

	// halaman utama (wajib login)
	facades.Route().Get("/", guard(web.Dashboard))
	facades.Route().Get("/stok", guard(web.Stok))
	facades.Route().Get("/gudang", guard(web.Gudang))
	facades.Route().Get("/transportasi", guard(web.Transportasi))
	facades.Route().Get("/mutasi", guard(web.Mutasi))
	facades.Route().Get("/dokumen", guard(web.Dokumen))
	facades.Route().Static("public", "./public")

	// tambah, ubah, hapus data (wajib login)
	// hak akses: tambah/ubah = Administrator dan Staf, hapus = Administrator,
	// setujui dokumen = Administrator dan Pengawas
	write, del, approve := controllers.CanWrite, controllers.CanDelete, controllers.CanApprove
	crud := controllers.NewCrudController()
	for _, key := range []string{"stok", "gudang", "transportasi", "dokumen"} {
		facades.Route().Get("/"+key+"/tambah", write(crud.Tambah(key)))
		facades.Route().Post("/"+key+"/tambah", write(crud.Simpan(key)))
		facades.Route().Get("/"+key+"/ubah/{id}", write(crud.Ubah(key)))
		facades.Route().Post("/"+key+"/ubah/{id}", write(crud.Perbarui(key)))
		facades.Route().Post("/"+key+"/hapus/{id}", del(crud.Hapus(key)))
	}
	facades.Route().Post("/dokumen/setujui/{id}", approve(crud.SetujuiDokumen))
	facades.Route().Get("/mutasi/tambah", write(crud.MutasiForm))
	facades.Route().Post("/mutasi/tambah", write(crud.MutasiSimpan))

	// kelola akun dan role (khusus Administrator)
	pg := controllers.NewPenggunaController()
	admin := controllers.AdminOnly
	facades.Route().Get("/pengguna", admin(pg.Index))
	facades.Route().Post("/pengguna/tambah", admin(pg.TambahAkun))
	facades.Route().Post("/pengguna/ubah-role/{id}", admin(pg.UbahRole))
	facades.Route().Post("/pengguna/reset-sandi/{id}", admin(pg.ResetSandi))
	facades.Route().Post("/pengguna/role/tambah", admin(pg.TambahRole))
	facades.Route().Post("/pengguna/role/hapus/{id}", admin(pg.HapusRole))

	userController := controllers.NewUserController()
	facades.Route().Get("/users", guard(userController.Index))

	productController := controllers.NewProductController()
	facades.Route().Get("/products", guard(productController.Index))
	facades.Route().Post("/products", guard(productController.Store))
	facades.Route().Get("/products/{id}", guard(productController.Show))
	facades.Route().Put("/products/{id}", guard(productController.Update))
	facades.Route().Delete("/products/{id}", guard(productController.Destroy))
}
