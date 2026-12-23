package controllers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
)

// AuthController menangani login memakai tabel users milik Laravel.
type AuthController struct{}

func NewAuthController() *AuthController {
	return &AuthController{}
}

type sessionUser struct {
	ID   string
	Name string
	Role string
	Exp  int64
}

const (
	cookieName  = "triatama_sesi"
	sessionAge  = 8 * 60 * 60 // detik
	maxFails    = 5
	failWindow  = 10 * time.Minute
	noKeyNotice = "APP_KEY di file .env masih kosong. Jalankan: go run . artisan key:generate, lalu jalankan ulang aplikasi."
)

var (
	failMu sync.Mutex
	fails  = map[string][]time.Time{}
)

func secretKey() []byte {
	return []byte(facades.Config().GetString("app.key"))
}

func sign(payload string, key []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(payload))
	return hex.EncodeToString(m.Sum(nil))
}

func makeToken(u sessionUser, key []byte) string {
	b, _ := json.Marshal(u)
	p := base64.RawURLEncoding.EncodeToString(b)
	return p + "." + sign(p, key)
}

func parseToken(tok string, key []byte) (sessionUser, bool) {
	var u sessionUser
	parts := strings.Split(tok, ".")
	if len(parts) != 2 || len(key) == 0 {
		return u, false
	}
	if !hmac.Equal([]byte(sign(parts[0], key)), []byte(parts[1])) {
		return u, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return u, false
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return u, false
	}
	if time.Now().Unix() > u.Exp {
		return u, false
	}
	return u, true
}

func currentUser(ctx http.Context) (sessionUser, bool) {
	tok := ctx.Request().Cookie(cookieName)
	if tok == "" {
		return sessionUser{}, false
	}
	return parseToken(tok, secretKey())
}

// applyUser mengisi nama dan peran pengguna di header halaman.
func applyUser(ctx http.Context, data map[string]any) {
	if u, ok := currentUser(ctx); ok {
		data["UserName"] = u.Name
		data["UserRole"] = u.Role
		// tampilkan role terbaru dari database (cookie bisa berisi nama role lama)
		if role, ok := dbRole(ctx); ok && role != "" {
			data["UserRole"] = role
		}
		// menu "Master Limbah" hanya muncul untuk Master Limbah dan Administrator
		if !userPerms(ctx).Master {
			if items, ok := data["Nav"].([]navItem); ok {
				for i := range items {
					kids := make([]navChild, 0, len(items[i].Children))
					for _, k := range items[i].Children {
						if k.URL != "/master-limbah" {
							kids = append(kids, k)
						}
					}
					items[i].Children = kids
				}
			}
		}
		// menu "Pengguna & Role" muncul untuk Administrator dan Direktur
		if userPerms(ctx).Users {
			if items, ok := data["Nav"].([]navItem); ok {
				data["Nav"] = append(items, penggunaNav(data["Active"] == "pengguna"))
			}
		} else if userPerms(ctx).Customers {
			// menu "Akun Customer" untuk Marketing
			if items, ok := data["Nav"].([]navItem); ok {
				data["Nav"] = append(items, customerNav(data["Active"] == "akun-customer"))
			}
		}
	}
}

// sameOrigin menolak permintaan yang mengubah data bila dikirim dari situs lain (CSRF).
func sameOrigin(ctx http.Context) bool {
	switch ctx.Request().Method() {
	case "GET", "HEAD", "OPTIONS":
		return true
	}
	src := ctx.Request().Header("Origin", "")
	if src == "" {
		src = ctx.Request().Header("Referer", "")
	}
	u, err := url.Parse(src)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, ctx.Request().Host())
}

func forbidden(ctx http.Context) http.Response {
	return ctx.Response().String(403, "Permintaan ditolak. Buka halaman aplikasi lalu coba lagi.")
}

// Guard membungkus halaman supaya hanya bisa dibuka setelah login.
func Guard(h func(ctx http.Context) http.Response) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		if !sameOrigin(ctx) {
			return forbidden(ctx)
		}
		if _, ok := currentUser(ctx); !ok {
			return ctx.Response().Redirect(302, "/login")
		}
		return h(ctx)
	}
}

func tooManyFails(email string) bool {
	failMu.Lock()
	defer failMu.Unlock()
	recent := fails[email][:0]
	for _, t := range fails[email] {
		if time.Since(t) < failWindow {
			recent = append(recent, t)
		}
	}
	fails[email] = recent
	return len(recent) >= maxFails
}

func addFail(email string) {
	failMu.Lock()
	defer failMu.Unlock()
	fails[email] = append(fails[email], time.Now())
}

func clearFails(email string) {
	failMu.Lock()
	defer failMu.Unlock()
	delete(fails, email)
}

func (a *AuthController) loginPage(ctx http.Context, email, msg string) http.Response {
	return ctx.Response().View().Make("login.tmpl", map[string]any{
		"Email":   email,
		"Error":   msg,
		"Company": "PT TRIATA MULIA INDONESIA",
	})
}

func (a *AuthController) Show(ctx http.Context) http.Response {
	if _, ok := currentUser(ctx); ok {
		return ctx.Response().Redirect(302, "/")
	}
	return a.loginPage(ctx, "", "")
}

func (a *AuthController) Login(ctx http.Context) http.Response {
	if !sameOrigin(ctx) {
		return forbidden(ctx)
	}
	email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email", "")))
	password := ctx.Request().Input("password", "")
	if email == "" || password == "" {
		return a.loginPage(ctx, email, "Email dan kata sandi wajib diisi.")
	}
	key := secretKey()
	if len(key) == 0 {
		return a.loginPage(ctx, email, noKeyNotice)
	}
	if tooManyFails(email) {
		return a.loginPage(ctx, email, "Terlalu banyak percobaan gagal. Coba lagi dalam 10 menit.")
	}

	var errs []string
	found := rows(&errs, "SELECT CAST(id AS TEXT) AS c1, COALESCE(name, '') AS c2, COALESCE(role, '') AS c3, COALESCE(password, '') AS c4 FROM users WHERE LOWER(email) = ? LIMIT 1", email)
	if len(errs) > 0 {
		facades.Log().Errorf("login: gagal membaca database: %s", errs[0])
		return a.loginPage(ctx, email, "Sedang ada gangguan. Coba lagi atau hubungi admin.")
	}
	if len(found) == 0 || bcrypt.CompareHashAndPassword([]byte(found[0].C4), []byte(password)) != nil {
		addFail(email)
		return a.loginPage(ctx, email, "Email atau kata sandi salah.")
	}

	clearFails(email)
	u := sessionUser{ID: found[0].C1, Name: found[0].C2, Role: found[0].C3, Exp: time.Now().Unix() + sessionAge}
	ctx.Response().Cookie(http.Cookie{
		Name:     cookieName,
		Value:    makeToken(u, key),
		Path:     "/",
		MaxAge:   sessionAge,
		HttpOnly: true,
		SameSite: "lax",
		Secure:   facades.Config().GetBool("session.secure"),
	})
	return ctx.Response().Redirect(303, "/")
}

func (a *AuthController) Logout(ctx http.Context) http.Response {
	if !sameOrigin(ctx) {
		return forbidden(ctx)
	}
	ctx.Response().Cookie(http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: "lax", Secure: facades.Config().GetBool("session.secure")})
	return ctx.Response().Redirect(303, "/login")
}
