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
//	Pengawas      : hanya melihat data dan menyetujui dokumen.
//	Staf (dan role lain buatan sendiri) : melihat, tambah, dan ubah data.
//	Akun tanpa role : hanya melihat.
type perms struct {
	Write   bool // tambah dan ubah data
	Delete  bool // hapus data
	Approve bool // setujui dokumen (status Selesai)
}

func permsFor(role string) perms {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "":
		return perms{}
	case "administrator":
		return perms{Write: true, Delete: true, Approve: true}
	case "pengawas":
		return perms{Approve: true}
	default:
		return perms{Write: true}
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
	return "Status \"Selesai\" hanya bisa ditetapkan oleh Pengawas atau Administrator."
}
