package controllers

import (
	"html/template"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
	"goravel/app/support"
)

// adminRole adalah nama role yang boleh membuka halaman Pengguna & Role.
const adminRole = "Administrator"

var (
	emailRe    = regexp.MustCompile(`^[^@\s]+@[^@\s]+$`)
	roleNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{1,49}$`)
)

// PenggunaController mengelola akun pengguna dan role-nya.
type PenggunaController struct{}

func NewPenggunaController() *PenggunaController {
	return &PenggunaController{}
}

type userView struct {
	ID, Name, Email, Role string
	Self                  bool
}

type roleView struct {
	ID, Name string
	Users    int64
	Locked   bool // Administrator atau masih dipakai akun
}

func iconUsers() template.HTML { return support.Icon("users", "size-[22px]") }

// penggunaNav menghasilkan item menu "Pengguna & Role" di sidebar.
func penggunaNav(active bool) navItem {
	cls := navBase + " " + navIdle
	if active {
		cls = navBase + " " + navActive
	}
	return navItem{Label: "Pengguna & Role", URL: "/pengguna", Icon: iconUsers(), Cls: cls}
}

// AdminOnly membungkus halaman supaya hanya Administrator yang bisa membukanya.
// Role dicek ulang ke database (bukan dari cookie), jadi perubahan role langsung berlaku.
func AdminOnly(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return Guard(func(ctx http.Context) http.Response {
		u, _ := currentUser(ctx)
		uid, _ := strconv.ParseInt(u.ID, 10, 64)
		var errs []string
		r := rows(&errs, "SELECT COALESCE(role, '') AS c1 FROM users WHERE id = ? LIMIT 1", uid)
		if len(errs) > 0 || len(r) == 0 || !strings.EqualFold(strings.TrimSpace(r[0].C1), adminRole) {
			return ctx.Response().Redirect(303, "/")
		}
		return h(ctx)
	})
}

func (c *PenggunaController) Index(ctx http.Context) http.Response {
	return c.page(ctx, map[string]string{}, nil)
}

func (c *PenggunaController) page(ctx http.Context, vals map[string]string, formErrs []string) http.Response {
	var errs []string
	data := base(&errs, "pengguna", "Pengguna & Role", "Kelola akun dan hak akses (role)", "")
	applyUser(ctx, data)
	me, _ := currentUser(ctx)

	roleRows := rows(&errs, `SELECT CAST(r.id AS TEXT) AS c1, r.name AS c2,
		CAST((SELECT COUNT(*) FROM users u WHERE u.role = r.name) AS TEXT) AS c3
		FROM roles r ORDER BY LOWER(r.name)`)
	roles := make([]roleView, 0, len(roleRows))
	for _, r := range roleRows {
		n, _ := strconv.ParseInt(r.C3, 10, 64)
		roles = append(roles, roleView{ID: r.C1, Name: r.C2, Users: n, Locked: n > 0 || strings.EqualFold(r.C2, adminRole)})
	}

	userRows := rows(&errs, "SELECT CAST(id AS TEXT) AS c1, COALESCE(name, '') AS c2, COALESCE(email, '') AS c3, COALESCE(role, '') AS c4 FROM users ORDER BY id")
	users := make([]userView, 0, len(userRows))
	for _, r := range userRows {
		users = append(users, userView{ID: r.C1, Name: r.C2, Email: r.C3, Role: r.C4, Self: r.C1 == me.ID})
	}

	if len(errs) > 0 {
		errs = append(errs, "Jika tabel roles belum ada, jalankan: go run . artisan migrate")
	}

	data["Roles"] = roles
	data["Users"] = users
	data["Vals"] = vals
	data["FormErrors"] = formErrs
	data["Flash"] = ctx.Request().Query("ok", "")
	data["FlashErr"] = ctx.Request().Query("gagal", "")
	data["Errors"] = errs
	return ctx.Response().View().Make("pengguna.tmpl", data)
}

func roleExists(errs *[]string, name string) bool {
	return scalar(errs, "SELECT COUNT(*) AS total FROM roles WHERE name = ?", name) > 0
}

// ---------- akun baru ----------

func (c *PenggunaController) TambahAkun(ctx http.Context) http.Response {
	name := strings.TrimSpace(ctx.Request().Input("name", ""))
	email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email", "")))
	password := ctx.Request().Input("password", "")
	role := strings.TrimSpace(ctx.Request().Input("role", ""))
	vals := map[string]string{"name": name, "email": email, "role": role}

	var errs []string
	if name == "" || len(name) > 100 {
		errs = append(errs, "Nama wajib diisi (maksimal 100 karakter).")
	}
	if !emailRe.MatchString(email) || len(email) > 150 {
		errs = append(errs, "Email tidak valid.")
	}
	if len(password) < 8 {
		errs = append(errs, "Kata sandi minimal 8 karakter.")
	}
	if len(password) > 72 {
		errs = append(errs, "Kata sandi maksimal 72 karakter.")
	}

	var dbErrs []string
	if role == "" || !roleExists(&dbErrs, role) {
		errs = append(errs, "Pilih role yang tersedia.")
	}
	if emailRe.MatchString(email) && scalar(&dbErrs, "SELECT COUNT(*) AS total FROM users WHERE LOWER(email) = ?", email) > 0 {
		errs = append(errs, "Email sudah dipakai akun lain.")
	}
	if len(dbErrs) > 0 {
		errs = append(errs, "Gagal membaca database: "+dbErrs[0])
	}
	if len(errs) > 0 {
		return c.page(ctx, vals, errs)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return c.page(ctx, vals, []string{"Gagal membuat kata sandi: " + err.Error()})
	}
	// awalan $2y$ supaya hash juga bisa dibaca aplikasi Laravel
	hashed := "$2y$" + strings.TrimPrefix(string(hash), "$2a$")

	if _, err := facades.Orm().Query().Exec("INSERT INTO users (name, email, password, role) VALUES (?, ?, ?, ?)", name, email, hashed, role); err != nil {
		return c.page(ctx, vals, []string{dbMessage(err)})
	}
	return flash(ctx, "/pengguna", "ok", "Akun "+email+" berhasil dibuat dengan role "+role+".")
}

// ---------- ubah role akun ----------

func (c *PenggunaController) UbahRole(ctx http.Context) http.Response {
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, "/pengguna", "gagal", "Akun tidak ditemukan.")
	}
	me, _ := currentUser(ctx)
	if strconv.FormatInt(id, 10) == me.ID {
		return flash(ctx, "/pengguna", "gagal", "Role akun Anda sendiri tidak bisa diubah (agar tidak terkunci dari halaman ini).")
	}

	role := strings.TrimSpace(ctx.Request().Input("role", ""))
	var errs []string
	if role == "" || !roleExists(&errs, role) {
		return flash(ctx, "/pengguna", "gagal", "Pilih role yang tersedia.")
	}
	if scalar(&errs, "SELECT COUNT(*) AS total FROM users WHERE id = ?", id) == 0 {
		return flash(ctx, "/pengguna", "gagal", "Akun tidak ditemukan.")
	}
	if len(errs) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Gagal membaca database: "+errs[0])
	}
	if _, err := facades.Orm().Query().Exec("UPDATE users SET role = ? WHERE id = ?", role, id); err != nil {
		return flash(ctx, "/pengguna", "gagal", dbMessage(err))
	}
	return flash(ctx, "/pengguna", "ok", "Role akun berhasil diubah menjadi "+role+". Hak aksesnya langsung berlaku.")
}

// ---------- reset kata sandi ----------

func (c *PenggunaController) ResetSandi(ctx http.Context) http.Response {
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, "/pengguna", "gagal", "Akun tidak ditemukan.")
	}
	password := ctx.Request().Input("password", "")
	if len(password) < 8 || len(password) > 72 {
		return flash(ctx, "/pengguna", "gagal", "Kata sandi baru harus 8-72 karakter.")
	}

	var errs []string
	r := rows(&errs, "SELECT COALESCE(email, '') AS c1, COALESCE(name, '') AS c2 FROM users WHERE id = ?", id)
	if len(errs) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Gagal membaca database: "+errs[0])
	}
	if len(r) == 0 {
		return flash(ctx, "/pengguna", "gagal", "Akun tidak ditemukan.")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return flash(ctx, "/pengguna", "gagal", "Gagal membuat kata sandi: "+err.Error())
	}
	hashed := "$2y$" + strings.TrimPrefix(string(hash), "$2a$")
	if _, err := facades.Orm().Query().Exec("UPDATE users SET password = ? WHERE id = ?", hashed, id); err != nil {
		return flash(ctx, "/pengguna", "gagal", dbMessage(err))
	}
	// buka blokir percobaan login yang gagal untuk akun ini
	clearFails(strings.ToLower(strings.TrimSpace(r[0].C1)))
	return flash(ctx, "/pengguna", "ok", "Kata sandi "+r[0].C2+" berhasil direset.")
}

// ---------- role ----------

func (c *PenggunaController) TambahRole(ctx http.Context) http.Response {
	name := strings.Join(strings.Fields(ctx.Request().Input("name", "")), " ")
	if !roleNameRe.MatchString(name) {
		return flash(ctx, "/pengguna", "gagal", "Nama role 2-50 karakter: huruf, angka, spasi, _ atau -.")
	}
	var errs []string
	if scalar(&errs, "SELECT COUNT(*) AS total FROM roles WHERE LOWER(name) = LOWER(?)", name) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Role \""+name+"\" sudah ada.")
	}
	if len(errs) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Gagal membaca database: "+errs[0])
	}
	if _, err := facades.Orm().Query().Exec("INSERT INTO roles (name, created_at, updated_at) VALUES (?, NOW(), NOW())", name); err != nil {
		return flash(ctx, "/pengguna", "gagal", dbMessage(err))
	}
	return flash(ctx, "/pengguna", "ok", "Role \""+name+"\" berhasil ditambahkan.")
}

func (c *PenggunaController) HapusRole(ctx http.Context) http.Response {
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, "/pengguna", "gagal", "Role tidak ditemukan.")
	}
	var errs []string
	r := rows(&errs, "SELECT name AS c1 FROM roles WHERE id = ?", id)
	if len(errs) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Gagal membaca database: "+errs[0])
	}
	if len(r) == 0 {
		return flash(ctx, "/pengguna", "gagal", "Role tidak ditemukan.")
	}
	name := r[0].C1
	if strings.EqualFold(name, adminRole) {
		return flash(ctx, "/pengguna", "gagal", "Role Administrator tidak bisa dihapus.")
	}
	if scalar(&errs, "SELECT COUNT(*) AS total FROM users WHERE role = ?", name) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Role \""+name+"\" masih dipakai akun. Pindahkan akunnya ke role lain dulu.")
	}
	if len(errs) > 0 {
		return flash(ctx, "/pengguna", "gagal", "Gagal membaca database: "+errs[0])
	}
	if _, err := facades.Orm().Query().Exec("DELETE FROM roles WHERE id = ?", id); err != nil {
		return flash(ctx, "/pengguna", "gagal", dbMessage(err))
	}
	return flash(ctx, "/pengguna", "ok", "Role \""+name+"\" dihapus.")
}
