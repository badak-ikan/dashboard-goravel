package controllers

import (
	"crypto/subtle"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
)

// ApiController melayani Open API (hanya baca) di /api/v1.
//
// Tiga tingkat akses:
//   - publik (tanpa kunci): katalog Master Limbah dan ringkasan per kategori
//   - opsional kunci: /ringkasan, bagian per_jenis hanya muncul bila memakai API key
//   - wajib kunci: /stok dan /gudang
//
// Yang TIDAK pernah dibuka: mutasi, transportasi, dokumen, dan akun pengguna.
type ApiController struct{}

func NewApiController() *ApiController {
	return &ApiController{}
}

const (
	apiVersion  = "1.1.0"
	apiLimit    = 60  // permintaan per menit untuk pengunjung tanpa kunci (per IP)
	apiLimitKey = 600 // permintaan per menit untuk pemegang API key (per kunci)
	apiWindow   = time.Minute
	apiMaxPer   = 100 // batas per_page
)

// ApiOnly: bila API_ONLY=true di .env, aplikasi hanya melayani /api/* (tanpa dashboard).
// Dipakai untuk instance yang dibuka ke internet.
func ApiOnly() bool {
	return strings.EqualFold(strings.TrimSpace(fmt.Sprint(facades.Config().Env("API_ONLY", false))), "true")
}

func envFlag(name string) bool {
	return strings.EqualFold(strings.TrimSpace(fmt.Sprint(facades.Config().Env(name, false))), "true")
}

// ---------- API key ----------

type apiKeyCfg struct {
	name string
	key  string
}

// apiKeys membaca API_KEYS dari .env. Format: "nama1:kunci1,nama2:kunci2".
// Kunci yang kurang dari 24 karakter diabaikan karena terlalu lemah.
func apiKeys() []apiKeyCfg {
	raw := strings.TrimSpace(fmt.Sprint(facades.Config().Env("API_KEYS", "")))
	if raw == "" {
		return nil
	}
	var out []apiKeyCfg
	for i, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, key := "", part
		if idx := strings.Index(part, ":"); idx > 0 {
			name, key = strings.TrimSpace(part[:idx]), strings.TrimSpace(part[idx+1:])
		}
		if len(key) < 24 {
			continue
		}
		if name == "" {
			name = "klien-" + strconv.Itoa(i+1)
		}
		out = append(out, apiKeyCfg{name: name, key: key})
	}
	return out
}

// apiKeyCheck: provided = ada kunci dikirim, valid = kunci cocok, name = pemilik kunci.
// Kunci dibaca dari header X-API-Key atau Authorization: Bearer (tidak dari URL).
func apiKeyCheck(ctx http.Context) (provided bool, valid bool, name string) {
	got := strings.TrimSpace(ctx.Request().Header("X-API-Key", ""))
	if got == "" {
		auth := strings.TrimSpace(ctx.Request().Header("Authorization", ""))
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
	}
	if got == "" {
		return false, false, ""
	}
	for _, k := range apiKeys() {
		if subtle.ConstantTimeCompare([]byte(got), []byte(k.key)) == 1 {
			return true, true, k.name
		}
	}
	return true, false, ""
}

// ---------- pembatas laju ----------

type apiBucket struct {
	count int
	reset time.Time
}

var (
	apiMu      sync.Mutex
	apiBuckets = map[string]*apiBucket{}
)

func apiAllow(id string, limit int) (bool, int, time.Time) {
	apiMu.Lock()
	defer apiMu.Unlock()
	now := time.Now()
	if len(apiBuckets) > 10000 {
		for k, b := range apiBuckets {
			if now.After(b.reset) {
				delete(apiBuckets, k)
			}
		}
	}
	b, ok := apiBuckets[id]
	if !ok || now.After(b.reset) {
		b = &apiBucket{reset: now.Add(apiWindow)}
		apiBuckets[id] = b
	}
	b.count++
	remaining := limit - b.count
	if remaining < 0 {
		remaining = 0
	}
	return b.count <= limit, remaining, b.reset
}

type apiMode int

const (
	apiPublic      apiMode = iota // tanpa kunci
	apiOptionalKey                // kunci opsional (membuka lebih banyak data)
	apiRequireKey                 // wajib kunci
)

// apiWrap membungkus endpoint: CORS, pembatas laju, pemeriksaan API key, dan cache singkat.
func apiWrap(mode apiMode, h func(ctx http.Context, full bool) http.Response) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		res := ctx.Response()
		res.Header("Access-Control-Allow-Origin", "*")
		res.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
		res.Header("Access-Control-Allow-Headers", "Content-Type, X-API-Key, Authorization")
		res.Header("X-Content-Type-Options", "nosniff")
		res.Header("Vary", "X-API-Key, Authorization")

		provided, valid, who := apiKeyCheck(ctx)
		id, limit := "ip:"+ctx.Request().Ip(), apiLimit
		if valid {
			id, limit = "key:"+who, apiLimitKey
		}
		ok, remaining, reset := apiAllow(id, limit)
		res.Header("X-RateLimit-Limit", strconv.Itoa(limit))
		res.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		res.Header("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		if !ok {
			res.Header("Retry-After", strconv.Itoa(int(time.Until(reset).Seconds())+1))
			return apiError(ctx, 429, "terlalu_banyak_permintaan", "Batas "+strconv.Itoa(limit)+" permintaan per menit terlampaui. Coba lagi sebentar lagi.")
		}

		if (mode == apiRequireKey && !valid) || (mode == apiOptionalKey && provided && !valid) {
			msg := "Endpoint ini membutuhkan API key. Kirim lewat header X-API-Key."
			if provided {
				msg = "API key tidak valid."
			}
			return apiError(ctx, 401, "tidak_diizinkan", msg)
		}

		if valid {
			res.Header("Cache-Control", "private, no-store")
		} else {
			res.Header("Cache-Control", "public, max-age=30")
		}
		return h(ctx, valid)
	}
}

func apiError(ctx http.Context, status int, code, message string) http.Response {
	return ctx.Response().Json(status, http.Json{"error": http.Json{"code": code, "message": message}})
}

// apiServerError mencatat detail kesalahan di log server, tetapi tidak membocorkannya ke publik.
func apiServerError(ctx http.Context, errs []string) http.Response {
	facades.Log().Error("api: " + strings.Join(errs, "; "))
	return apiError(ctx, 500, "kesalahan_server", "Terjadi kesalahan pada server.")
}

// ---------- pembantu ----------

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// nullIfEmpty: kolom kosong tampil sebagai null di JSON.
func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func apiPaging(ctx http.Context) (int, int) {
	page := ctx.Request().QueryInt("page", 1)
	per := ctx.Request().QueryInt("per_page", 20)
	if page < 1 {
		page = 1
	}
	if per < 1 {
		per = 20
	}
	if per > apiMaxPer {
		per = apiMaxPer
	}
	return page, per
}

func apiMeta(page, per int, total int64) http.Json {
	return http.Json{
		"page":        page,
		"per_page":    per,
		"total":       total,
		"total_pages": int(math.Ceil(float64(total) / float64(per))),
	}
}

func validKategori(k string) bool {
	return k == "" || strings.EqualFold(k, "B3") || strings.EqualFold(k, "Non-B3")
}

// ---------- endpoint publik ----------

func (c *ApiController) Index() func(ctx http.Context) http.Response {
	return apiWrap(apiPublic, func(ctx http.Context, full bool) http.Response {
		return ctx.Response().Json(http.StatusOK, http.Json{
			"name":    "Waste Management & Inventory API - PT Triata Mulia Indonesia",
			"version": apiVersion,
			"docs":    "/api/v1/docs",
			"openapi": "/api/v1/openapi.json",
			"endpoints": []string{
				"GET /api/v1/master-limbah",
				"GET /api/v1/master-limbah/{id atau kode}",
				"GET /api/v1/ringkasan",
				"GET /api/v1/stok (API key)",
				"GET /api/v1/gudang (API key)",
			},
		})
	})
}

const masterSelect = "CAST(id AS TEXT) AS c1, kode AS c2, nama AS c3, kategori AS c4, COALESCE(kode_b3, '') AS c5, COALESCE(karakteristik, '') AS c6, COALESCE(wujud, '') AS c7, COALESCE(sumber, '') AS c8, COALESCE(keterangan, '') AS c9"

func masterJSON(r rawRow) http.Json {
	id, _ := strconv.ParseInt(r.C1, 10, 64)
	return http.Json{
		"id":            id,
		"kode":          r.C2,
		"nama":          r.C3,
		"kategori":      r.C4,
		"kode_b3":       nullIfEmpty(r.C5),
		"karakteristik": nullIfEmpty(r.C6),
		"wujud":         nullIfEmpty(r.C7),
		"sumber":        nullIfEmpty(r.C8),
		"keterangan":    nullIfEmpty(r.C9),
	}
}

// MasterList: GET /api/v1/master-limbah?q=&kategori=&page=&per_page=
func (c *ApiController) MasterList() func(ctx http.Context) http.Response {
	return apiWrap(apiPublic, func(ctx http.Context, full bool) http.Response {
		var errs []string
		q := strings.TrimSpace(ctx.Request().Query("q", ""))
		kategori := strings.TrimSpace(ctx.Request().Query("kategori", ""))
		page, per := apiPaging(ctx)
		if !validKategori(kategori) {
			return apiError(ctx, 400, "parameter_tidak_valid", "Parameter kategori harus B3 atau Non-B3.")
		}

		where := "status = 'Aktif'"
		var args []any
		if kategori != "" {
			where += " AND LOWER(kategori) = LOWER(?)"
			args = append(args, kategori)
		}
		if q != "" {
			like := "%" + likeEscaper.Replace(q) + "%"
			where += " AND (kode ILIKE ? OR nama ILIKE ? OR COALESCE(karakteristik, '') ILIKE ? OR COALESCE(sumber, '') ILIKE ?)"
			args = append(args, like, like, like, like)
		}

		total := scalar(&errs, "SELECT COUNT(*) AS total FROM waste_masters WHERE "+where, args...)
		listArgs := append(append([]any{}, args...), per, (page-1)*per)
		list := rows(&errs, "SELECT "+masterSelect+" FROM waste_masters WHERE "+where+" ORDER BY kode LIMIT ? OFFSET ?", listArgs...)
		if len(errs) > 0 {
			return apiServerError(ctx, errs)
		}

		data := make([]http.Json, 0, len(list))
		for _, r := range list {
			data = append(data, masterJSON(r))
		}
		return ctx.Response().Json(http.StatusOK, http.Json{"data": data, "meta": apiMeta(page, per, total)})
	})
}

// MasterShow: GET /api/v1/master-limbah/{id}  ({id} boleh angka id atau kode, contoh LM-001)
func (c *ApiController) MasterShow() func(ctx http.Context) http.Response {
	return apiWrap(apiPublic, func(ctx http.Context, full bool) http.Response {
		var errs []string
		key := strings.TrimSpace(ctx.Request().Route("id"))
		sql := "SELECT " + masterSelect + " FROM waste_masters WHERE status = 'Aktif' AND "
		var args []any
		if n, err := strconv.ParseInt(key, 10, 64); err == nil {
			sql += "id = ?"
			args = append(args, n)
		} else {
			sql += "LOWER(kode) = LOWER(?)"
			args = append(args, key)
		}
		r := rows(&errs, sql+" LIMIT 1", args...)
		if len(errs) > 0 {
			return apiServerError(ctx, errs)
		}
		if len(r) == 0 {
			return apiError(ctx, 404, "tidak_ditemukan", "Master limbah tidak ditemukan.")
		}
		return ctx.Response().Json(http.StatusOK, http.Json{"data": masterJSON(r[0])})
	})
}

// Ringkasan: GET /api/v1/ringkasan
// Tanpa kunci: total dan per kategori. Dengan API key (atau API_PUBLIC_PER_JENIS=true): ditambah per_jenis.
func (c *ApiController) Ringkasan() func(ctx http.Context) http.Response {
	return apiWrap(apiOptionalKey, func(ctx http.Context, full bool) http.Response {
		var errs []string
		list := rows(&errs, `SELECT kategori AS c1, MIN(TRIM(jenis)) AS c2, CAST(COALESCE(SUM(stok_kg), 0) AS TEXT) AS c3
			FROM waste_stocks
			WHERE kategori IS NOT NULL AND jenis IS NOT NULL AND TRIM(jenis) <> ''
			GROUP BY kategori, LOWER(TRIM(jenis))
			ORDER BY kategori, MIN(TRIM(jenis))`)
		aktif := scalar(&errs, "SELECT COUNT(*) AS total FROM waste_masters WHERE status = 'Aktif'")
		if len(errs) > 0 {
			return apiServerError(ctx, errs)
		}

		var total float64
		order := []string{}
		kat := map[string]float64{}
		jml := map[string]int{}
		perJenis := make([]http.Json, 0, len(list))
		for _, r := range list {
			kg := parseFloat(r.C3)
			total += kg
			if _, ok := kat[r.C1]; !ok {
				order = append(order, r.C1)
			}
			kat[r.C1] += kg
			jml[r.C1]++
			perJenis = append(perJenis, http.Json{"jenis": r.C2, "kategori": r.C1, "total_kg": round2(kg)})
		}
		perKategori := make([]http.Json, 0, len(order))
		for _, k := range order {
			perKategori = append(perKategori, http.Json{"kategori": k, "total_kg": round2(kat[k]), "jumlah_jenis": jml[k]})
		}

		data := http.Json{
			"diperbarui":          time.Now().Format(time.RFC3339),
			"total_kg":            round2(total),
			"jumlah_master_aktif": aktif,
			"per_kategori":        perKategori,
		}
		if full || envFlag("API_PUBLIC_PER_JENIS") {
			data["per_jenis"] = perJenis
		}
		return ctx.Response().Json(http.StatusOK, http.Json{"data": data})
	})
}

// ---------- endpoint dengan API key ----------

// StokList: GET /api/v1/stok?q=&kategori=&jenis=&lokasi=&status=&page=&per_page=
func (c *ApiController) StokList() func(ctx http.Context) http.Response {
	return apiWrap(apiRequireKey, func(ctx http.Context, full bool) http.Response {
		var errs []string
		q := strings.TrimSpace(ctx.Request().Query("q", ""))
		kategori := strings.TrimSpace(ctx.Request().Query("kategori", ""))
		page, per := apiPaging(ctx)
		if !validKategori(kategori) {
			return apiError(ctx, 400, "parameter_tidak_valid", "Parameter kategori harus B3 atau Non-B3.")
		}

		where := "1 = 1"
		var args []any
		if kategori != "" {
			where += " AND LOWER(kategori) = LOWER(?)"
			args = append(args, kategori)
		}
		for _, col := range []string{"jenis", "lokasi", "status"} {
			if v := strings.TrimSpace(ctx.Request().Query(col, "")); v != "" {
				where += " AND LOWER(" + col + ") = LOWER(?)"
				args = append(args, v)
			}
		}
		if q != "" {
			like := "%" + likeEscaper.Replace(q) + "%"
			where += " AND (kode ILIKE ? OR jenis ILIKE ? OR lokasi ILIKE ?)"
			args = append(args, like, like, like)
		}

		total := scalar(&errs, "SELECT COUNT(*) AS total FROM waste_stocks WHERE "+where, args...)
		listArgs := append(append([]any{}, args...), per, (page-1)*per)
		list := rows(&errs, `SELECT CAST(id AS TEXT) AS c1, kode AS c2, kategori AS c3, jenis AS c4, CAST(stok_kg AS TEXT) AS c5,
			COALESCE(lokasi, '') AS c6, COALESCE(status, '') AS c7, COALESCE(CAST(tanggal_masuk AS TEXT), '') AS c8
			FROM waste_stocks WHERE `+where+` ORDER BY id LIMIT ? OFFSET ?`, listArgs...)
		if len(errs) > 0 {
			return apiServerError(ctx, errs)
		}

		data := make([]http.Json, 0, len(list))
		for _, r := range list {
			id, _ := strconv.ParseInt(r.C1, 10, 64)
			data = append(data, http.Json{
				"id":            id,
				"kode":          r.C2,
				"kategori":      r.C3,
				"jenis":         r.C4,
				"stok_kg":       round2(parseFloat(r.C5)),
				"lokasi":        nullIfEmpty(r.C6),
				"status":        nullIfEmpty(r.C7),
				"tanggal_masuk": nullIfEmpty(r.C8),
			})
		}
		return ctx.Response().Json(http.StatusOK, http.Json{"data": data, "meta": apiMeta(page, per, total)})
	})
}

// GudangList: GET /api/v1/gudang
func (c *ApiController) GudangList() func(ctx http.Context) http.Response {
	return apiWrap(apiRequireKey, func(ctx http.Context, full bool) http.Response {
		var errs []string
		list := rows(&errs, `SELECT w.kode AS c1, w.nama AS c2, CAST(w.kapasitas_kg AS TEXT) AS c3,
			CAST(COALESCE((SELECT SUM(s.stok_kg) FROM waste_stocks s WHERE s.lokasi = w.kode), 0) AS TEXT) AS c4
			FROM warehouses w ORDER BY w.kode LIMIT 500`)
		if len(errs) > 0 {
			return apiServerError(ctx, errs)
		}
		data := make([]http.Json, 0, len(list))
		for _, r := range list {
			kap, isi := parseFloat(r.C3), parseFloat(r.C4)
			persen := 0.0
			if kap > 0 {
				persen = round2(isi / kap * 100)
			}
			data = append(data, http.Json{
				"kode":          r.C1,
				"nama":          r.C2,
				"kapasitas_kg":  round2(kap),
				"terisi_kg":     round2(isi),
				"persen_terisi": persen,
			})
		}
		return ctx.Response().Json(http.StatusOK, http.Json{"data": data})
	})
}

// ---------- dokumentasi ----------

// OpenAPI: GET /api/v1/openapi.json
func (c *ApiController) OpenAPI() func(ctx http.Context) http.Response {
	return apiWrap(apiPublic, func(ctx http.Context, full bool) http.Response {
		return ctx.Response().Json(http.StatusOK, openAPISpec())
	})
}

// Docs: GET /api/v1/docs (halaman dokumentasi interaktif, Swagger UI)
func (c *ApiController) Docs() func(ctx http.Context) http.Response {
	return apiWrap(apiPublic, func(ctx http.Context, full bool) http.Response {
		return ctx.Response().Data(http.StatusOK, "text/html; charset=utf-8", []byte(docsHTML))
	})
}

const docsHTML = `<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Dokumentasi API - Waste Management &amp; Inventory</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui.css">
</head>
<body>
<div id="swagger-ui"></div>
<noscript>Aktifkan JavaScript untuk melihat dokumentasi, atau buka <a href="/api/v1/openapi.json">/api/v1/openapi.json</a>.</noscript>
<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui-bundle.js"></script>
<script>
window.onload = function () {
  window.ui = SwaggerUIBundle({ url: '/api/v1/openapi.json', dom_id: '#swagger-ui' });
};
</script>
</body>
</html>`

func openAPISpec() http.Json {
	j := func(kv ...any) http.Json {
		m := http.Json{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	ref := func(name string) http.Json { return http.Json{"$ref": "#/components/schemas/" + name} }
	body := func(desc, schema string) http.Json {
		return j("description", desc, "content", j("application/json", j("schema", ref(schema))))
	}
	errResp := func(desc string) http.Json { return body(desc, "Error") }
	str := func(example string) http.Json { return j("type", "string", "nullable", true, "example", example) }
	num := j("type", "number")
	pageParams := []any{
		j("name", "page", "in", "query", "description", "Nomor halaman (mulai dari 1).", "schema", j("type", "integer", "minimum", 1, "default", 1)),
		j("name", "per_page", "in", "query", "description", "Jumlah data per halaman (maksimal 100).", "schema", j("type", "integer", "minimum", 1, "maximum", apiMaxPer, "default", 20)),
	}
	kategoriParam := j("name", "kategori", "in", "query", "description", "Saring berdasarkan kategori.", "schema", j("type", "string", "enum", []string{"B3", "Non-B3"}))
	withKey := []any{j("ApiKeyAuth", []string{})}

	return j(
		"openapi", "3.0.3",
		"info", j(
			"title", "Waste Management & Inventory API",
			"version", apiVersion,
			"description", "API (hanya baca) milik PT Triata Mulia Indonesia untuk katalog jenis limbah, ringkasan stok, serta data stok dan gudang. "+
				"Endpoint Master Limbah dan ringkasan per kategori terbuka untuk publik ("+strconv.Itoa(apiLimit)+" permintaan per menit per IP). "+
				"Endpoint bertanda gembok membutuhkan API key di header X-API-Key ("+strconv.Itoa(apiLimitKey)+" permintaan per menit per kunci). "+
				"Gunakan API key dari server Anda, jangan menaruhnya di JavaScript browser.",
		),
		"servers", []any{j("url", "/api/v1")},
		"paths", j(
			"/master-limbah", j("get", j(
				"summary", "Daftar master limbah",
				"description", "Hanya master berstatus Aktif. Mendukung pencarian, filter kategori, dan pagination.",
				"tags", []string{"Master Limbah"},
				"parameters", append([]any{
					j("name", "q", "in", "query", "description", "Cari di kode, nama, karakteristik, dan sumber.", "schema", j("type", "string")),
					kategoriParam,
				}, pageParams...),
				"responses", j("200", body("Berhasil", "MasterList"), "400", errResp("Parameter tidak valid"), "429", errResp("Batas permintaan terlampaui"), "500", errResp("Kesalahan server")),
			)),
			"/master-limbah/{id}", j("get", j(
				"summary", "Detail master limbah",
				"description", "Cari berdasarkan id angka atau kode, contoh: 1 atau LM-001.",
				"tags", []string{"Master Limbah"},
				"parameters", []any{j("name", "id", "in", "path", "required", true, "description", "Id angka atau kode master.", "schema", j("type", "string"), "example", "LM-001")},
				"responses", j("200", body("Berhasil", "MasterDetail"), "404", errResp("Tidak ditemukan"), "429", errResp("Batas permintaan terlampaui"), "500", errResp("Kesalahan server")),
			)),
			"/ringkasan", j("get", j(
				"summary", "Ringkasan stok limbah",
				"description", "Total stok (kg) dan total per kategori. Dengan API key, ditambah rincian per jenis limbah (per_jenis).",
				"tags", []string{"Ringkasan"},
				"security", []any{j(), j("ApiKeyAuth", []string{})},
				"responses", j("200", body("Berhasil", "RingkasanResponse"), "401", errResp("API key tidak valid"), "429", errResp("Batas permintaan terlampaui"), "500", errResp("Kesalahan server")),
			)),
			"/stok", j("get", j(
				"summary", "Daftar stok limbah",
				"description", "Membutuhkan API key. Filter jenis, lokasi (kode gudang), dan status memakai kecocokan penuh tanpa membedakan huruf besar-kecil.",
				"tags", []string{"Stok (API key)"},
				"security", withKey,
				"parameters", append([]any{
					j("name", "q", "in", "query", "description", "Cari di kode, jenis, dan lokasi.", "schema", j("type", "string")),
					kategoriParam,
					j("name", "jenis", "in", "query", "description", "Nama jenis limbah.", "schema", j("type", "string")),
					j("name", "lokasi", "in", "query", "description", "Kode gudang.", "schema", j("type", "string")),
					j("name", "status", "in", "query", "description", "Status stok.", "schema", j("type", "string", "enum", []string{"Tersedia", "Proses", "Dijadwalkan"})),
				}, pageParams...),
				"responses", j("200", body("Berhasil", "StokList"), "400", errResp("Parameter tidak valid"), "401", errResp("API key tidak ada atau tidak valid"), "429", errResp("Batas permintaan terlampaui"), "500", errResp("Kesalahan server")),
			)),
			"/gudang", j("get", j(
				"summary", "Daftar gudang",
				"description", "Membutuhkan API key. Menampilkan kapasitas dan jumlah yang terisi.",
				"tags", []string{"Gudang (API key)"},
				"security", withKey,
				"responses", j("200", body("Berhasil", "GudangList"), "401", errResp("API key tidak ada atau tidak valid"), "429", errResp("Batas permintaan terlampaui"), "500", errResp("Kesalahan server")),
			)),
		),
		"components", j(
			"securitySchemes", j("ApiKeyAuth", j("type", "apiKey", "in", "header", "name", "X-API-Key")),
			"schemas", j(
				"Master", j("type", "object", "properties", j(
					"id", j("type", "integer", "example", 1),
					"kode", j("type", "string", "example", "LM-001"),
					"nama", j("type", "string", "example", "Oli Bekas"),
					"kategori", j("type", "string", "enum", []string{"B3", "Non-B3"}),
					"kode_b3", str("A102d"),
					"karakteristik", str("Mudah Terbakar"),
					"wujud", str("Cair"),
					"sumber", str("Perawatan mesin"),
					"keterangan", str("-"),
				)),
				"Meta", j("type", "object", "properties", j(
					"page", j("type", "integer"), "per_page", j("type", "integer"),
					"total", j("type", "integer"), "total_pages", j("type", "integer"),
				)),
				"MasterList", j("type", "object", "properties", j("data", j("type", "array", "items", ref("Master")), "meta", ref("Meta"))),
				"MasterDetail", j("type", "object", "properties", j("data", ref("Master"))),
				"Stok", j("type", "object", "properties", j(
					"id", j("type", "integer"),
					"kode", j("type", "string", "example", "STK-001"),
					"kategori", j("type", "string", "enum", []string{"B3", "Non-B3"}),
					"jenis", j("type", "string", "example", "Oli Bekas"),
					"stok_kg", num,
					"lokasi", str("A1"),
					"status", str("Tersedia"),
					"tanggal_masuk", j("type", "string", "format", "date", "nullable", true),
				)),
				"StokList", j("type", "object", "properties", j("data", j("type", "array", "items", ref("Stok")), "meta", ref("Meta"))),
				"Gudang", j("type", "object", "properties", j(
					"kode", j("type", "string", "example", "A1"),
					"nama", j("type", "string", "example", "Gudang A1"),
					"kapasitas_kg", num, "terisi_kg", num, "persen_terisi", num,
				)),
				"GudangList", j("type", "object", "properties", j("data", j("type", "array", "items", ref("Gudang")))),
				"RingkasanResponse", j("type", "object", "properties", j("data", j("type", "object", "properties", j(
					"diperbarui", j("type", "string", "format", "date-time"),
					"total_kg", num,
					"jumlah_master_aktif", j("type", "integer"),
					"per_kategori", j("type", "array", "items", j("type", "object", "properties", j(
						"kategori", j("type", "string"), "total_kg", num, "jumlah_jenis", j("type", "integer"),
					))),
					"per_jenis", j("type", "array", "description", "Hanya muncul bila memakai API key.", "items", j("type", "object", "properties", j(
						"jenis", j("type", "string"), "kategori", j("type", "string"), "total_kg", num,
					))),
				)))),
				"Error", j("type", "object", "properties", j("error", j("type", "object", "properties", j(
					"code", j("type", "string", "example", "tidak_ditemukan"),
					"message", j("type", "string"),
				)))),
			),
		),
	)
}
