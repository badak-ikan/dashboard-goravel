package routes

import (
	"goravel/app/facades"
	"goravel/app/http/controllers"
)

func registerApi() {
	api := controllers.NewApiController()
	facades.Route().Get("/api/v1", api.Index())
	facades.Route().Get("/api/v1/docs", api.Docs())
	facades.Route().Get("/api/v1/openapi.json", api.OpenAPI())
	facades.Route().Get("/api/v1/master-limbah", api.MasterList())
	facades.Route().Get("/api/v1/master-limbah/{id}", api.MasterShow())
	facades.Route().Get("/api/v1/ringkasan", api.Ringkasan())
	facades.Route().Get("/api/v1/stok", api.StokList())
	facades.Route().Get("/api/v1/gudang", api.GudangList())
}

func Web() {
	// instance publik: bila API_ONLY=true di .env, hanya /api/* yang dilayani
	// (dashboard, login, dan halaman internal tidak ada sama sekali)
	if controllers.ApiOnly() {
		facades.Route().Get("/", controllers.NewApiController().Index())
		registerApi()
		return
	}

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
	facades.Route().Get("/master-limbah", controllers.CanManageMaster(web.MasterLimbah))
	facades.Route().Get("/gudang", guard(web.Gudang))
	facades.Route().Get("/transportasi", guard(web.Transportasi))
	facades.Route().Get("/mutasi", guard(web.Mutasi))
	facades.Route().Get("/dokumen", guard(web.Dokumen))
	facades.Route().Static("public", "./public")

	// tambah, ubah, hapus data (wajib login)
	// hak akses per role: lihat controllers/permission.go
	// (hapus = Administrator, setujui dokumen = Administrator dan Pengawas)
	write, del, approve := controllers.CanWrite, controllers.CanDelete, controllers.CanApprove
	crud := controllers.NewCrudController()
	for _, key := range []string{"stok", "master-limbah", "gudang", "transportasi", "dokumen"} {
		w, d := write, del
		if key == "master-limbah" {
			// Master Limbah hanya untuk role Master Limbah dan Administrator
			w, d = controllers.CanManageMaster, controllers.CanManageMaster
		}
		if key == "transportasi" {
			// Transportasi: kelola hanya untuk role Transportasi dan Administrator
			w, d = controllers.CanManageTransport, controllers.CanManageTransport
		}
		switch key {
		case "stok", "gudang":
			w = controllers.CanWriteOps
		case "dokumen":
			w = controllers.CanWriteDocs
		}
		facades.Route().Get("/"+key+"/tambah", w(crud.Tambah(key)))
		facades.Route().Post("/"+key+"/tambah", w(crud.Simpan(key)))
		facades.Route().Get("/"+key+"/ubah/{id}", w(crud.Ubah(key)))
		facades.Route().Post("/"+key+"/ubah/{id}", w(crud.Perbarui(key)))
		facades.Route().Post("/"+key+"/hapus/{id}", d(crud.Hapus(key)))
	}
	facades.Route().Post("/dokumen/setujui/{id}", approve(crud.SetujuiDokumen))
	facades.Route().Get("/mutasi/tambah", controllers.CanWriteOps(crud.MutasiForm))
	facades.Route().Post("/mutasi/tambah", controllers.CanWriteOps(crud.MutasiSimpan))

	// kelola akun dan role (Administrator dan Direktur)
	pg := controllers.NewPenggunaController()
	admin := controllers.AdminOnly
	users := controllers.CanManageUsers
	// ubah transaksi barang masuk/keluar/pindah (khusus Administrator)
	facades.Route().Get("/mutasi/ubah/{id}", admin(crud.MutasiUbah))
	facades.Route().Post("/mutasi/ubah/{id}", admin(crud.MutasiPerbarui))
	facades.Route().Post("/mutasi/hapus/{id}", admin(crud.MutasiHapus))
	facades.Route().Get("/pengguna", users(pg.Index))
	facades.Route().Post("/pengguna/tambah", users(pg.TambahAkun))
	facades.Route().Post("/pengguna/ubah-role/{id}", users(pg.UbahRole))
	facades.Route().Post("/pengguna/reset-sandi/{id}", users(pg.ResetSandi))
	facades.Route().Post("/pengguna/role/tambah", users(pg.TambahRole))
	facades.Route().Post("/pengguna/role/hapus/{id}", users(pg.HapusRole))
	facades.Route().Post("/pengguna/role/kunci/{id}", users(pg.KunciRole))

	// akun Customer (Marketing, Administrator, dan Direktur)
	cc := controllers.NewCustomerController()
	cust := controllers.CanManageCustomers
	facades.Route().Get("/customer", cust(cc.Index))
	facades.Route().Post("/customer/tambah", cust(cc.TambahAkun))
	facades.Route().Post("/customer/reset-sandi/{id}", cust(cc.ResetSandi))

	userController := controllers.NewUserController()
	facades.Route().Get("/users", guard(userController.Index))

	productController := controllers.NewProductController()
	facades.Route().Get("/products", guard(productController.Index))
	facades.Route().Post("/products", guard(productController.Store))
	facades.Route().Get("/products/{id}", guard(productController.Show))
	facades.Route().Put("/products/{id}", guard(productController.Update))
	facades.Route().Delete("/products/{id}", guard(productController.Destroy))

	// Open API (hanya baca): dokumentasi di /api/v1/docs
	registerApi()
}
