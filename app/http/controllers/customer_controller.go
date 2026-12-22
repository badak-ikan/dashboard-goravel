package controllers

import (
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
)

// CustomerController dipakai role Marketing untuk membuat dan mereset akun Customer.
// Role akun yang dibuat selalu Customer; akun lain tidak bisa disentuh dari halaman ini.
type CustomerController struct{}

func NewCustomerController() *CustomerController {
	return &CustomerController{}
}

// ensureCustomerRole memastikan role Customer ada (dan menyamakan nama lama).
func ensureCustomerRole() {
	renameRoles()
	_, _ = facades.Orm().Query().Exec(`INSERT INTO roles (name, created_at, updated_at) SELECT ?, NOW(), NOW() WHERE NOT EXISTS (SELECT 1 FROM roles WHERE name = ?)`, customerRole, customerRole)
}

func (c *CustomerController) Index(ctx http.Context) http.Response {
	return c.page(ctx, map[string]string{}, nil)
}

func (c *CustomerController) page(ctx http.Context, vals map[string]string, formErrs []string) http.Response {
	var errs []string
	ensureCustomerRole()
	data := base(&errs, "akun-customer", "Akun Customer", "Buat dan kelola akun customer", "")
	applyUser(ctx, data)

	userRows := rows(&errs, "SELECT CAST(id AS TEXT) AS c1, COALESCE(name, '') AS c2, COALESCE(email, '') AS c3 FROM users WHERE role = ? ORDER BY id", customerRole)
	users := make([]userView, 0, len(userRows))
	for _, r := range userRows {
		users = append(users, userView{ID: r.C1, Name: r.C2, Email: r.C3, Role: customerRole})
	}

	data["Users"] = users
	data["Vals"] = vals
	data["FormErrors"] = formErrs
	data["Flash"] = ctx.Request().Query("ok", "")
	data["FlashErr"] = ctx.Request().Query("gagal", "")
	data["Errors"] = errs
	return ctx.Response().View().Make("customer.tmpl", data)
}

// TambahAkun membuat akun baru dengan role Customer (role tidak bisa dipilih).
func (c *CustomerController) TambahAkun(ctx http.Context) http.Response {
	name := strings.TrimSpace(ctx.Request().Input("name", ""))
	email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email", "")))
	password := ctx.Request().Input("password", "")
	vals := map[string]string{"name": name, "email": email}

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
	if emailRe.MatchString(email) && scalar(&dbErrs, "SELECT COUNT(*) AS total FROM users WHERE LOWER(email) = ?", email) > 0 {
		errs = append(errs, "Email sudah dipakai akun lain.")
	}
	if len(dbErrs) > 0 {
		errs = append(errs, "Gagal membaca database: "+dbErrs[0])
	}
	if len(errs) > 0 {
		return c.page(ctx, vals, errs)
	}

	ensureCustomerRole()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return c.page(ctx, vals, []string{"Gagal membuat kata sandi: " + err.Error()})
	}
	// awalan $2y$ supaya hash juga bisa dibaca aplikasi Laravel
	hashed := "$2y$" + strings.TrimPrefix(string(hash), "$2a$")

	if _, err := facades.Orm().Query().Exec("INSERT INTO users (name, email, password, role) VALUES (?, ?, ?, ?)", name, email, hashed, customerRole); err != nil {
		return c.page(ctx, vals, []string{dbMessage(err)})
	}
	return flash(ctx, "/customer", "ok", "Akun customer "+email+" berhasil dibuat.")
}

// ResetSandi mengganti kata sandi akun Customer. Akun dengan role lain ditolak.
func (c *CustomerController) ResetSandi(ctx http.Context) http.Response {
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, "/customer", "gagal", "Akun tidak ditemukan.")
	}
	password := ctx.Request().Input("password", "")
	if len(password) < 8 || len(password) > 72 {
		return flash(ctx, "/customer", "gagal", "Kata sandi baru harus 8-72 karakter.")
	}

	var errs []string
	r := rows(&errs, "SELECT COALESCE(email, '') AS c1, COALESCE(name, '') AS c2 FROM users WHERE id = ? AND role = ?", id, customerRole)
	if len(errs) > 0 {
		return flash(ctx, "/customer", "gagal", "Gagal membaca database: "+errs[0])
	}
	if len(r) == 0 {
		return flash(ctx, "/customer", "gagal", "Hanya akun Customer yang bisa diatur dari halaman ini.")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		return flash(ctx, "/customer", "gagal", "Gagal membuat kata sandi: "+err.Error())
	}
	hashed := "$2y$" + strings.TrimPrefix(string(hash), "$2a$")
	if _, err := facades.Orm().Query().Exec("UPDATE users SET password = ? WHERE id = ? AND role = ?", hashed, id, customerRole); err != nil {
		return flash(ctx, "/customer", "gagal", dbMessage(err))
	}
	clearFails(strings.ToLower(strings.TrimSpace(r[0].C1)))
	return flash(ctx, "/customer", "ok", "Kata sandi "+r[0].C2+" berhasil direset.")
}

// customerNav menghasilkan item menu "Akun Customer" di sidebar.
func customerNav(active bool) navItem {
	cls := navBase + " " + navIdle
	if active {
		cls = navBase + " " + navActive
	}
	return navItem{Label: "Akun Customer", URL: "/customer", Icon: iconUsers(), Cls: cls}
}
