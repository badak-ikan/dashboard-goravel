package controllers

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
)

// perms adalah hak akses sebuah role.
//
//	Administrator : semua, termasuk hapus data, setujui dokumen, kelola akun.
//	Direktur      : di bawah Administrator, di atas Pengawas. Melihat semua data,
//	                menyetujui dokumen, menambah/mengubah semua modul (termasuk
//	                Master Limbah dan Transportasi). Tidak bisa menghapus data
//	                umum atau mengubah/menghapus transaksi stok. Boleh mengelola
//	                akun dan role, kecuali yang menyangkut Administrator
//	                (tidak bisa membuat, mengubah, atau mereset akun Administrator).
//	Pengawas      : hanya melihat data dan menyetujui dokumen.
//	Master Limbah : melihat data, dan satu-satunya selain Administrator yang
//	                boleh membuka serta mengelola menu Master Limbah.
//	Transportasi  : melihat data, dan satu-satunya selain Administrator yang
//	                boleh menambah, mengubah, dan menghapus data Transportasi.
//	Operasional   : melihat data; tambah/ubah Stok Limbah dan Gudang serta
//	                mencatat Barang Masuk & Keluar. Tidak bisa menghapus.
//	Administrasi Dokumen : melihat data; tambah/ubah Dokumen (tanpa status
//	                Selesai, itu hak Pengawas/Administrator).
//	Marketing     : melihat data, dan membuat/mereset akun Customer lewat menu
//	                Akun Customer. Tidak bisa membuka Pengguna & Role.
//	Customer      : hanya melihat semua data (dulu bernama Viewer).
//	Staf : melihat, tambah, dan ubah data,
//	                kecuali Master Limbah (tidak bisa dibuka) dan Transportasi (hanya lihat).
//	Akun tanpa role dan role buatan sendiri : hanya melihat.
type perms struct {
	Write     bool // tambah dan ubah data
	Delete    bool // hapus data
	Approve   bool // setujui dokumen (status Selesai)
	Master    bool // buka dan kelola menu Master Limbah
	Transport bool // tambah, ubah, hapus data Transportasi
	Ops       bool // tambah/ubah Stok dan Gudang, catat Barang Masuk & Keluar
	Docs      bool // tambah/ubah Dokumen
	Users     bool // kelola akun dan role (halaman Pengguna & Role)
	Customers bool // buat dan reset akun Customer (halaman Akun Customer)
}

// masterRole adalah nama role yang mengelola Master Limbah.
const masterRole = "Master Limbah"

// transportRole adalah nama role yang mengelola data Transportasi.
const transportRole = "Transport"

// role bawaan lain; dibuat otomatis di halaman Pengguna & Role.
const (
	opsRole       = "Operasional"
	docsRole      = "Administrasi Dokumen"
	customerRole  = "Customer"
	directorRole  = "Direktur"
	marketingRole = "Marketing"
)

func permsFor(role string) perms {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "":
		return perms{}
	case "administrator", "admin it triatama":
		return perms{Write: true, Delete: true, Approve: true, Master: true, Transport: true, Users: true}
	case "direktur":
		return perms{Write: true, Approve: true, Master: true, Transport: true, Ops: true, Docs: true, Users: true}
	case "pengawas":
		return perms{Approve: true}
	case "master limbah":
		return perms{Master: true}
	case "transportasi", "transport":
		return perms{Transport: true}
	case "operasional":
		return perms{Ops: true}
	case "administrasi dokumen":
		return perms{Docs: true}
	case "marketing":
		return perms{Customers: true}
	case "customer", "viewer":
		return perms{}
	case "staf":
		return perms{Write: true}
	default:
		// role buatan sendiri yang belum diatur: hanya melihat
		return perms{}
	}
}

// dbRole membaca role terbaru dari database, bukan dari cookie,
// jadi perubahan role langsung berlaku.
func dbRole(ctx http.Context) (string, bool) {
	u, ok := currentUser(ctx)
	if !ok {
		return "", false
	}
	uid, err := strconv.ParseInt(u.ID, 10, 64)
	if err != nil {
		return "", false
	}
	var errs []string
	r := rows(&errs, "SELECT COALESCE(role, '') AS c1 FROM users WHERE id = ? LIMIT 1", uid)
	if len(errs) > 0 || len(r) == 0 {
		return "", false
	}
	return strings.TrimSpace(r[0].C1), true
}

func userPerms(ctx http.Context) perms {
	role, ok := dbRole(ctx)
	if !ok {
		return perms{}
	}
	return permsFor(role)
}

func requirePerm(check func(perms) bool, h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return Guard(func(ctx http.Context) http.Response {
		if !check(userPerms(ctx)) {
			return ctx.Response().Redirect(303, "/")
		}
		return h(ctx)
	})
}

// CanWrite: halaman tambah dan ubah data.
func CanWrite(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Write }, h)
}

// CanDelete: hapus data.
func CanDelete(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Delete }, h)
}

// CanApprove: menyetujui dokumen.
func CanApprove(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Approve }, h)
}

// CanManageMaster: halaman Master Limbah (lihat, tambah, ubah, hapus).
// Hanya role Master Limbah dan Administrator.
func CanManageMaster(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Master }, h)
}

// CanManageTransport: tambah, ubah, hapus data Transportasi.
// Hanya role Transportasi dan Administrator; role lain hanya melihat.
func CanManageTransport(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Transport }, h)
}

// CanManageUsers: halaman Pengguna & Role. Administrator dan Direktur.
func CanManageUsers(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Users }, h)
}

// CanManageCustomers: halaman Akun Customer. Marketing, Administrator, dan Direktur.
func CanManageCustomers(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Customers || p.Users }, h)
}

// CanWriteOps: tambah/ubah Stok, Gudang, dan catat Barang Masuk & Keluar.
func CanWriteOps(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Write || p.Ops }, h)
}

// CanWriteDocs: tambah/ubah Dokumen.
func CanWriteDocs(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return requirePerm(func(p perms) bool { return p.Write || p.Docs }, h)
}

// SetujuiDokumen mengubah dokumen "Perlu Tanda Tangan" menjadi "Selesai".
func (c *CrudController) SetujuiDokumen(ctx http.Context) http.Response {
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, "/dokumen", "gagal", "Dokumen tidak ditemukan.")
	}
	var errs []string
	if scalar(&errs, "SELECT COUNT(*) AS total FROM documents WHERE id = ? AND status = 'Perlu Tanda Tangan'", id) == 0 {
		return flash(ctx, "/dokumen", "gagal", "Dokumen tidak ditemukan atau tidak sedang menunggu tanda tangan.")
	}
	if _, err := facades.Orm().Query().Exec("UPDATE documents SET status = 'Selesai' WHERE id = ?", id); err != nil {
		return flash(ctx, "/dokumen", "gagal", dbMessage(err))
	}
	return flash(ctx, "/dokumen", "ok", "Dokumen disetujui dan ditandai Selesai.")
}

// docApproveBlock mencegah staf menetapkan status "Selesai" pada dokumen.
func docApproveBlock(ctx http.Context, key string, vals map[string]string, id int64) string {
	if key != "dokumen" || vals["status"] != "Selesai" || userPerms(ctx).Approve {
		return ""
	}
	if id > 0 {
		var errs []string
		r := rows(&errs, "SELECT COALESCE(status, '') AS c1 FROM documents WHERE id = ?", id)
		if len(r) > 0 && r[0].C1 == "Selesai" {
			return ""
		}
	}
	return "Status \"Selesai\" hanya bisa ditetapkan oleh Pengawas atau Admin IT Triatama."
}

// userIsAdmin: akun yang sedang login berperan Administrator (dicek ke database).
func userIsAdmin(ctx http.Context) bool {
	role, ok := dbRole(ctx)
	return ok && isAdminName(role)
}
