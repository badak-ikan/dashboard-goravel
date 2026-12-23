package controllers

import (
	"fmt"
	"html/template"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
	"goravel/app/support"
)

type WebController struct{}

func NewWebController() *WebController {
	return &WebController{}
}

// ---------- tipe bantu ----------

type rawRow struct {
	C1  string `gorm:"column:c1"`
	C2  string `gorm:"column:c2"`
	C3  string `gorm:"column:c3"`
	C4  string `gorm:"column:c4"`
	C5  string `gorm:"column:c5"`
	C6  string `gorm:"column:c6"`
	C7  string `gorm:"column:c7"`
	C8  string `gorm:"column:c8"`
	C9  string `gorm:"column:c9"`
	RID string `gorm:"column:rid"`
}

func (r rawRow) cols() []string {
	return []string{r.C1, r.C2, r.C3, r.C4, r.C5, r.C6, r.C7, r.C8, r.C9}
}

type numRow struct {
	Total int64 `gorm:"column:total"`
}

type cell struct {
	Text    string
	Badge   string
	ID      string
	Pending bool // dokumen menunggu tanda tangan
}

type pageLink struct {
	Label    string
	URL      string
	Cls      string
	Disabled bool
}

type navChild struct {
	Label  string
	URL    string
	Active bool
}

type navItem struct {
	Label    string
	URL      string
	Icon     template.HTML
	Cls      string
	Children []navChild
	Open     bool
}

type notif struct {
	Title string
	Desc  string
	Time  string
	URL   string
	Dot   string
	Soft  string
	Icon  template.HTML
}

type statCard struct {
	Title   string
	Value   string
	Card    string
	IconCls string
	Icon    template.HTML
	Kind    string // delta | nobase | note
	Delta   int
	Up      bool
	Note    string
	Trend   template.HTML
}

type activity struct {
	Title string
	Desc  string
	Time  string
	Soft  string
	Icon  template.HTML
}

type quickAction struct {
	Title string
	Desc  string
	URL   string
	Tile  string
	Soft  string
	Icon  template.HTML
}

var badgeClass = map[string]string{
	"Tersedia":           "bg-green-100 text-green-700",
	"Aktif":              "bg-green-100 text-green-700",
	"Nonaktif":           "bg-slate-100 text-slate-700",
	"Proses":             "bg-blue-100 text-blue-700",
	"Dijadwalkan":        "bg-slate-100 text-slate-700",
	"Dalam Perjalanan":   "bg-blue-100 text-blue-700",
	"Selesai":            "bg-green-100 text-green-700",
	"Draft":              "bg-slate-100 text-slate-700",
	"Perlu Tanda Tangan": "bg-amber-100 text-amber-700",
	"masuk":              "bg-green-100 text-green-700",
	"keluar":             "bg-orange-100 text-orange-700",
	"pindah":             "bg-blue-100 text-blue-700",
}

const (
	navBase     = "relative flex h-11 items-center gap-2.5 whitespace-nowrap rounded-lg pl-3.5 pr-2 text-[13px] font-medium transition"
	navActive   = "bg-blue-700 font-semibold text-white before:absolute before:-left-3 before:top-0 before:h-full before:w-1 before:bg-blue-500"
	navIdle     = "text-blue-100 hover:bg-blue-800"
	navSummary  = "cursor-pointer list-none text-blue-100 hover:bg-blue-800 [&::-webkit-details-marker]:hidden"
	pageBtn     = "flex size-9 items-center justify-center rounded-lg border"
	pageBtnOn   = "border-blue-900 bg-blue-900 font-semibold text-white"
	pageBtnIdle = "border-gray-300 text-slate-700 hover:bg-slate-50"
	pageBtnOff  = "border-gray-200 text-slate-400"
)

// ---------- database ----------

func scalar(errs *[]string, sql string, args ...any) int64 {
	var r numRow
	if err := facades.Orm().Query().Raw(sql, args...).Scan(&r); err != nil {
		*errs = append(*errs, err.Error())
		return 0
	}
	return r.Total
}

func rows(errs *[]string, sql string, args ...any) []rawRow {
	var out []rawRow
	if err := facades.Orm().Query().Raw(sql, args...).Scan(&out); err != nil {
		*errs = append(*errs, err.Error())
		return nil
	}
	return out
}

type listSpec struct {
	Key       string
	Title     string
	Subtitle  string
	Path      string
	Headers   []string
	From      string
	Select    string
	Search    []string
	Order     string
	KgCols    []int // nomor kolom (mulai 1) yang diformat "x.xxx kg"
	DateCols  []int
	Badge     int
	Ucfirst   []int
	IDCol     string // kolom id untuk tombol ubah/hapus
	DateCol   string // kolom tanggal untuk filter rentang
	Dari      string
	Sampai    string
	AddURL    string // alamat tombol Tambah Data
	CanEdit   bool   // tampilkan tombol ubah/hapus
	AdminEdit bool   // tombol ubah dan hapus, khusus Administrator
}

var (
	specStok = listSpec{
		DateCol: "tanggal_masuk",
		Key: "stok", Title: "Data Stok Limbah", Subtitle: "Daftar stok limbah B3 dan Non-B3", Path: "/stok",
		Headers: []string{"Kode Limbah", "Kategori", "Jenis Limbah", "Stok", "Lokasi", "Status"},
		From:    "waste_stocks",
		Select:  "kode AS c1, kategori AS c2, jenis AS c3, CAST(stok_kg AS TEXT) AS c4, lokasi AS c5, status AS c6",
		Search:  []string{"kode", "kategori", "jenis", "lokasi", "status"},
		Order:   "id", KgCols: []int{4}, Badge: 6,
		IDCol: "id", AddURL: "/stok/tambah", CanEdit: true,
	}
	specMaster = listSpec{
		Key: "master-limbah", Title: "Master Limbah", Subtitle: "Data master jenis limbah B3 dan Non-B3", Path: "/master-limbah",
		Headers: []string{"Kode", "Nama Limbah", "Kategori", "Kode B3", "Karakteristik", "Wujud", "Status"},
		From:    "waste_masters",
		Select:  "kode AS c1, nama AS c2, kategori AS c3, COALESCE(kode_b3, '') AS c4, COALESCE(karakteristik, '') AS c5, COALESCE(wujud, '') AS c6, status AS c7",
		Search:  []string{"kode", "nama", "kategori", "kode_b3", "karakteristik", "wujud", "sumber", "status"},
		Order:   "kode", Badge: 7,
		IDCol: "id", AddURL: "/master-limbah/tambah", CanEdit: true,
	}
	specGudang = listSpec{
		Key: "gudang", Title: "Gudang", Subtitle: "Kapasitas dan keterisian gudang", Path: "/gudang",
		Headers: []string{"Kode", "Nama Gudang", "Kapasitas", "Terisi"},
		From:    "warehouses w",
		Select:  "w.kode AS c1, w.nama AS c2, CAST(w.kapasitas_kg AS TEXT) AS c3, CAST(COALESCE((SELECT SUM(s.stok_kg) FROM waste_stocks s WHERE s.lokasi = w.kode), 0) AS TEXT) AS c4",
		Search:  []string{"w.kode", "w.nama"},
		Order:   "w.kode", KgCols: []int{3, 4},
		IDCol: "w.id", AddURL: "/gudang/tambah", CanEdit: true,
	}
	specTransport = listSpec{
		DateCol: "tanggal",
		Key: "transportasi", Title: "Transportasi", Subtitle: "Pantau pengangkutan limbah", Path: "/transportasi",
		Headers: []string{"Nomor", "Kendaraan", "Driver", "Tujuan", "Kategori", "Berat", "Tanggal", "Status"},
		From:    "transports",
		Select:  "nomor AS c1, kendaraan AS c2, COALESCE(driver, '') AS c3, tujuan AS c4, kategori AS c5, CAST(berat_kg AS TEXT) AS c6, TO_CHAR(tanggal, 'YYYY-MM-DD') AS c7, status AS c8",
		Search:  []string{"nomor", "kendaraan", "driver", "tujuan", "status"},
		Order:   "tanggal DESC, id DESC", KgCols: []int{6}, DateCols: []int{7}, Badge: 8,
		IDCol: "id", AddURL: "/transportasi/tambah", CanEdit: true,
	}
	specMutasi = listSpec{
		DateCol: "m.tanggal",
		Key: "mutasi", Title: "Barang Masuk & Keluar", Subtitle: "Riwayat penerimaan, pengiriman, dan pemindahan stok", Path: "/mutasi",
		Headers: []string{"Nomor", "Tipe", "Kode Limbah", "Jenis", "Jumlah", "Tanggal", "Dari", "Ke"},
		From:    "stock_movements m JOIN waste_stocks s ON s.id = m.waste_stock_id",
		Select:  "m.nomor AS c1, m.tipe AS c2, s.kode AS c3, s.jenis AS c4, CAST(m.jumlah_kg AS TEXT) AS c5, TO_CHAR(m.tanggal, 'YYYY-MM-DD') AS c6, COALESCE(m.lokasi_asal, '') AS c7, COALESCE(m.lokasi_tujuan, '') AS c8",
		Search:  []string{"m.nomor", "m.tipe", "s.kode", "s.jenis"},
		Order:   "m.tanggal DESC, m.id DESC", KgCols: []int{5}, DateCols: []int{6}, Badge: 2, Ucfirst: []int{2},
		IDCol: "m.id", AddURL: "/mutasi/tambah", AdminEdit: true,
	}
	specDokumen = listSpec{
		DateCol: "tanggal",
		Key: "dokumen", Title: "Dokumen", Subtitle: "Manifest dan dokumen limbah", Path: "/dokumen",
		Headers: []string{"Nomor", "Judul", "Jenis", "Tanggal", "Status"},
		From:    "documents",
		Select:  "nomor AS c1, judul AS c2, jenis AS c3, TO_CHAR(tanggal, 'YYYY-MM-DD') AS c4, status AS c5",
		Search:  []string{"nomor", "judul", "jenis", "status"},
		Order:   "tanggal DESC, id DESC", DateCols: []int{4}, Badge: 5,
		IDCol: "id", AddURL: "/dokumen/tambah", CanEdit: true,
	}
)

func contains(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// fetch mengambil satu halaman data sesuai spesifikasi + pencarian.
func fetch(errs *[]string, spec listSpec, q string, page, per int) ([][]cell, int64) {
	where := ""
	var args []any
	if q != "" {
		parts := make([]string, 0, len(spec.Search))
		for _, c := range spec.Search {
			parts = append(parts, "COALESCE(CAST("+c+" AS TEXT), '') ILIKE ?")
			args = append(args, "%"+q+"%")
		}
		where = " WHERE (" + strings.Join(parts, " OR ") + ")"
	}
	addCond := func(cond string, val string) {
		if where == "" {
			where = " WHERE " + cond
		} else {
			where += " AND " + cond
		}
		args = append(args, val)
	}
	if spec.DateCol != "" && spec.Dari != "" {
		addCond(spec.DateCol+" >= CAST(? AS DATE)", spec.Dari)
	}
	if spec.DateCol != "" && spec.Sampai != "" {
		addCond(spec.DateCol+" <= CAST(? AS DATE)", spec.Sampai)
	}

	total := scalar(errs, "SELECT COUNT(*) AS total FROM "+spec.From+where, args...)

	sel := spec.Select
	if spec.IDCol != "" {
		sel += ", CAST(" + spec.IDCol + " AS TEXT) AS rid"
	}
	listArgs := append(append([]any{}, args...), per, (page-1)*per)
	raw := rows(errs, "SELECT "+sel+" FROM "+spec.From+where+" ORDER BY "+spec.Order+" LIMIT ? OFFSET ?", listArgs...)

	out := make([][]cell, 0, len(raw))
	for _, r := range raw {
		cols := r.cols()
		pending := spec.Key == "dokumen" && spec.Badge > 0 && cols[spec.Badge-1] == "Perlu Tanda Tangan"
		line := make([]cell, 0, len(spec.Headers))
		for i := range spec.Headers {
			n := i + 1
			text := cols[i]
			if contains(spec.KgCols, n) {
				text = support.Kg(text)
			}
			if contains(spec.DateCols, n) {
				text = support.Date(text)
			}
			c := cell{Text: text, ID: r.RID, Pending: pending}
			if spec.Badge == n {
				c.Badge = badgeClass[cols[i]]
				if c.Badge == "" {
					c.Badge = "bg-slate-100 text-slate-700"
				}
			}
			if contains(spec.Ucfirst, n) {
				c.Text = support.Ucfirst(c.Text)
			}
			line = append(line, c)
		}
		out = append(out, line)
	}
	return out, total
}

func pager(path, q string, page, per int, total int64) (links []pageLink, from, to int) {
	last := int(math.Ceil(float64(total) / float64(per)))
	if last < 1 {
		last = 1
	}
	link := func(p int) string {
		v := url.Values{}
		if q != "" {
			v.Set("q", q)
		}
		if p > 1 {
			v.Set("page", strconv.Itoa(p))
		}
		if len(v) == 0 {
			return path
		}
		return path + "?" + v.Encode()
	}

	links = append(links, pageLink{Label: "‹", URL: link(page - 1), Cls: pageBtn + " " + pageBtnIdle, Disabled: page <= 1})
	start := page - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > last {
		end = last
	}
	for p := start; p <= end; p++ {
		cls := pageBtn + " " + pageBtnIdle
		if p == page {
			cls = pageBtn + " " + pageBtnOn
		}
		links = append(links, pageLink{Label: strconv.Itoa(p), URL: link(p), Cls: cls})
	}
	links = append(links, pageLink{Label: "›", URL: link(page + 1), Cls: pageBtn + " " + pageBtnIdle, Disabled: page >= last})

	if total > 0 {
		from = (page-1)*per + 1
		to = from + per - 1
		if int64(to) > total {
			to = int(total)
		}
	}
	return links, from, to
}

// ---------- kerangka halaman ----------

func nav(active string) []navItem {
	icon := func(name string) template.HTML { return support.Icon(name, "size-[22px]") }
	single := func(label, path, ic, key string) navItem {
		cls := navBase + " " + navIdle
		if active == key {
			cls = navBase + " " + navActive
		}
		return navItem{Label: label, URL: path, Icon: icon(ic), Cls: cls}
	}
	return []navItem{
		single("Dashboard", "/", "home", "dashboard"),
		{
			Label: "Data Inventory", Icon: icon("package"), Cls: navBase + " " + navSummary, Open: active == "stok" || active == "master-limbah",
			Children: []navChild{
				{Label: "Stok Limbah", URL: "/stok", Active: active == "stok"},
				{Label: "Master Limbah", URL: "/master-limbah", Active: active == "master-limbah"},
			},
		},
		single("Transportasi", "/transportasi", "truck", "transportasi"),
		single("Gudang", "/gudang", "warehouse", "gudang"),
		single("Barang Masuk & Keluar", "/mutasi", "swap", "mutasi"),
		single("Dokumen", "/dokumen", "file", "dokumen"),
	}
}

func notifications(errs *[]string) []notif {
	var out []notif

	for _, r := range rows(errs, `SELECT w.nama AS c1, CAST(CAST(ROUND(COALESCE(t.total, 0) * 100.0 / w.kapasitas_kg) AS INTEGER) AS TEXT) AS c2
		FROM warehouses w
		LEFT JOIN (SELECT lokasi, SUM(stok_kg) AS total FROM waste_stocks GROUP BY lokasi) t ON t.lokasi = w.kode
		WHERE w.kapasitas_kg > 0 AND COALESCE(t.total, 0) * 100.0 / w.kapasitas_kg >= 80
		ORDER BY w.kode`) {
		out = append(out, notif{Title: "Kapasitas gudang > 80%", Desc: fmt.Sprintf("%s (%s%%)", r.C1, r.C2), Time: "Saat ini", URL: "/gudang",
			Dot: "bg-red-500", Soft: "bg-red-100 text-red-600", Icon: support.Icon("triangle-alert", "size-[18px]")})
	}

	for _, r := range rows(errs, `SELECT kode AS c1, CAST(90 - (CURRENT_DATE - tanggal_masuk) AS TEXT) AS c2
		FROM waste_stocks
		WHERE kategori = 'B3' AND stok_kg > 0 AND tanggal_masuk IS NOT NULL AND 90 - (CURRENT_DATE - tanggal_masuk) <= 30
		ORDER BY tanggal_masuk`) {
		left, _ := strconv.Atoi(r.C2)
		if left < 0 {
			left = 0
		}
		out = append(out, notif{Title: "Masa penyimpanan mendekati batas", Desc: fmt.Sprintf("Limbah kode %s (≤ %d hari)", r.C1, left), Time: "Saat ini", URL: "/stok",
			Dot: "bg-amber-500", Soft: "bg-amber-100 text-amber-500", Icon: support.Icon("alert", "size-[18px]")})
	}

	for _, r := range rows(errs, `SELECT jenis AS c1, nomor AS c2 FROM documents WHERE status = 'Perlu Tanda Tangan' ORDER BY created_at DESC LIMIT 10`) {
		out = append(out, notif{Title: "Dokumen perlu ditandatangani", Desc: fmt.Sprintf("%s No. %s", r.C1, r.C2), Time: "Menunggu", URL: "/dokumen",
			Dot: "bg-blue-500", Soft: "bg-blue-100 text-blue-700", Icon: support.Icon("info", "size-[18px]")})
	}
	return out
}

func base(errs *[]string, active, title, subtitle, q string) map[string]any {
	n := notifications(errs)
	shown := n
	if len(shown) > 5 {
		shown = shown[:5]
	}
	return map[string]any{
		"Title":      title,
		"Subtitle":   subtitle,
		"Nav":        nav(active),
		"Active":     active,
		"Company":    "PT TRIATA MULIA INDONESIA",
		"UserName":   "Admin",
		"UserRole":   adminRole,
		"Notifs":     shown,
		"NotifCount": len(n),
		"IconSearch": support.Icon("search", "pointer-events-none absolute left-4 top-1/2 size-5 -translate-y-1/2 text-slate-600"),
		"IconBell":   support.Icon("bell", "size-6"),
		"IconUser":   support.Icon("user", "size-6"),
		"IconLogout": support.Icon("log-out", "size-[22px]"),
		"LogoutCls":  navBase + " w-full " + navIdle,
		"IconMenu":   support.Icon("menu", "size-6"),
		"IconChev":   support.Icon("chevron-down", "size-4 transition group-open:rotate-180"),
		"Q":          q,
	}
}

// ---------- halaman daftar ----------

func (c *WebController) list(ctx http.Context, spec listSpec) http.Response {
	var errs []string
	q := strings.TrimSpace(ctx.Request().Query("q", ""))
	page := ctx.Request().QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	const per = 10

	if spec.DateCol != "" {
		spec.Dari = validDate(ctx.Request().Query("dari", ""))
		spec.Sampai = validDate(ctx.Request().Query("sampai", ""))
	}
	if ctx.Request().Query("export", "") == "xlsx" {
		return exportXLSX(ctx, spec, q)
	}

	if spec.Key == "stok" || spec.Key == "master-limbah" {
		ensureMasters(&errs)
	}
	data := base(&errs, spec.Key, spec.Title, spec.Subtitle, q)
	applyUser(ctx, data)
	cells, total := fetch(&errs, spec, q, page, per)
	links, from, to := pager(spec.Path, q, page, per, total)
	filter := filterQuery(q, spec)
	// halaman berikutnya tetap memakai filter tanggal
	dates := filterQuery("", spec).Encode()
	for i := range links {
		if dates == "" {
			break
		}
		sep := "?"
		if strings.Contains(links[i].URL, "?") {
			sep = "&"
		}
		links[i].URL += sep + dates
	}
	filter.Set("export", "xlsx")

	p := userPerms(ctx)
	canEdit := spec.CanEdit && p.Write
	canDelete := spec.CanEdit && p.Delete
	canApprove := spec.Key == "dokumen" && p.Approve
	addURL := spec.AddURL
	if !p.Write {
		addURL = ""
	}
	switch {
	case spec.Key == "master-limbah":
		// Master Limbah: hanya role Master Limbah dan Administrator
		canEdit, canDelete = p.Master, p.Master
		if !p.Master {
			addURL = ""
		} else {
			addURL = spec.AddURL
		}
	case spec.Key == "transportasi":
		// Transportasi: semua role melihat, kelola hanya Transportasi dan Administrator
		canEdit, canDelete = p.Transport, p.Transport
		if p.Transport {
			addURL = spec.AddURL
		} else {
			addURL = ""
		}
	case spec.Key == "stok" || spec.Key == "gudang":
		// Operasional ikut boleh tambah/ubah (hapus tetap hak Administrator)
		canEdit = p.Write || p.Ops
		if canEdit {
			addURL = spec.AddURL
		}
	case spec.Key == "dokumen":
		// Administrasi Dokumen ikut boleh tambah/ubah
		canEdit = p.Write || p.Docs
		if canEdit {
			addURL = spec.AddURL
		}
	case spec.AdminEdit:
		// Barang Masuk & Keluar: catat oleh Operasional/Staf/Administrator,
		// ubah dan hapus hanya untuk Administrator
		adm := userIsAdmin(ctx)
		canEdit, canDelete = adm, adm
		if p.Write || p.Ops {
			addURL = spec.AddURL
		}
	}

	cols := len(spec.Headers)
	if canEdit || canDelete || canApprove {
		cols++
	}

	data["Headers"] = spec.Headers
	data["Rows"] = cells
	data["Total"] = total
	data["From"] = from
	data["To"] = to
	data["Pages"] = links
	data["Path"] = spec.Path
	data["HasDate"] = spec.DateCol != ""
	data["Dari"] = spec.Dari
	data["Sampai"] = spec.Sampai
	data["ExportURL"] = spec.Path + "?" + filter.Encode()
	data["AddURL"] = addURL
	data["CanEdit"] = canEdit
	data["CanDelete"] = canDelete
	data["CanApprove"] = canApprove
	data["Cols"] = cols
	data["Flash"] = ctx.Request().Query("ok", "")
	data["FlashErr"] = ctx.Request().Query("gagal", "")
	data["Errors"] = errs
	return ctx.Response().View().Make("list.tmpl", data)
}

func (c *WebController) Stok(ctx http.Context) http.Response   { return c.list(ctx, specStok) }
func (c *WebController) Gudang(ctx http.Context) http.Response { return c.list(ctx, specGudang) }
func (c *WebController) MasterLimbah(ctx http.Context) http.Response {
	return c.list(ctx, specMaster)
}
func (c *WebController) Transportasi(ctx http.Context) http.Response {
	return c.list(ctx, specTransport)
}
func (c *WebController) Mutasi(ctx http.Context) http.Response  { return c.list(ctx, specMutasi) }
func (c *WebController) Dokumen(ctx http.Context) http.Response { return c.list(ctx, specDokumen) }

// ---------- dashboard ----------

func delta(now, diff int64) (int, bool) {
	then := now - diff
	if then > 0 {
		return int(math.Round(float64(diff) / float64(then) * 100)), true
	}
	return 0, false
}

func (c *WebController) Dashboard(ctx http.Context) http.Response {
	var errs []string
	q := strings.TrimSpace(ctx.Request().Query("q", ""))
	page := ctx.Request().QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	const per = 5

	total := scalar(&errs, "SELECT COALESCE(SUM(stok_kg), 0) AS total FROM waste_stocks")
	b3 := scalar(&errs, "SELECT COALESCE(SUM(stok_kg), 0) AS total FROM waste_stocks WHERE kategori = 'B3'")
	nonB3 := scalar(&errs, "SELECT COALESCE(SUM(stok_kg), 0) AS total FROM waste_stocks WHERE kategori = 'Non-B3'")
	active := scalar(&errs, "SELECT COUNT(*) AS total FROM transports WHERE status = 'Dalam Perjalanan'")

	since := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	moveSQL := `SELECT COALESCE(SUM(CASE WHEN m.tipe = 'masuk' THEN m.jumlah_kg ELSE -m.jumlah_kg END), 0) AS total
		FROM stock_movements m JOIN waste_stocks s ON s.id = m.waste_stock_id
		WHERE m.tanggal >= CAST(? AS DATE) AND m.tipe IN ('masuk', 'keluar')`
	chgAll := scalar(&errs, moveSQL, since)
	chgB3 := scalar(&errs, moveSQL+" AND s.kategori = 'B3'", since)
	chgNon := scalar(&errs, moveSQL+" AND s.kategori = 'Non-B3'", since)

	mk := func(title string, value int64, diff int64, card, iconCls, icon string) statCard {
		s := statCard{Title: title, Value: support.Num(value) + " kg", Card: card, IconCls: iconCls, Icon: support.Icon(icon, "size-7")}
		if d, ok := delta(value, diff); ok {
			s.Kind = "delta"
			s.Up = d >= 0
			if d < 0 {
				d = -d
			}
			s.Delta = d
			if s.Up {
				s.Trend = support.Icon("arrow-up", "size-3.5")
			} else {
				s.Trend = support.Icon("arrow-down", "size-3.5")
			}
		} else {
			s.Kind = "nobase"
		}
		return s
	}
	stats := []statCard{
		mk("Total Stok Limbah", total, chgAll, "bg-blue-50 border-blue-100", "bg-blue-700 text-white", "package"),
		mk("Total Limbah B3", b3, chgB3, "bg-blue-50 border-blue-100", "bg-blue-200 text-blue-800", "hazard"),
		mk("Total Limbah Non-B3", nonB3, chgNon, "bg-yellow-50 border-yellow-200", "bg-yellow-300 text-blue-700", "recycle"),
		{Title: "Pengangkutan Aktif", Value: strconv.FormatInt(active, 10) + " Unit", Card: "bg-blue-50 border-blue-100",
			IconCls: "bg-blue-200 text-blue-800", Icon: support.Icon("truck", "size-7"), Kind: "note", Note: "Dalam perjalanan"},
	}

	capTotal := scalar(&errs, "SELECT COALESCE(SUM(kapasitas_kg), 0) AS total FROM warehouses")
	percent := 0
	if capTotal > 0 {
		percent = int(math.Round(float64(total) / float64(capTotal) * 100))
		if percent > 100 {
			percent = 100
		}
	}
	circ := 2 * math.Pi * 70
	free := capTotal - total
	if free < 0 {
		free = 0
	}
	capacity := map[string]any{
		"Percent": percent,
		"Dash":    fmt.Sprintf("%.1f %.1f", circ*float64(percent)/100, circ),
		"Filled":  support.Num(total) + " kg",
		"Free":    support.Num(free) + " kg",
		"Total":   support.Num(capTotal) + " kg",
	}

	var acts []activity
	for _, r := range rows(&errs, `SELECT m.tipe AS c1, m.nomor AS c2, CAST(m.jumlah_kg AS TEXT) AS c3,
			COALESCE(m.lokasi_asal, '') AS c4, COALESCE(m.lokasi_tujuan, '') AS c5, TO_CHAR(m.created_at, 'YYYY-MM-DD HH24:MI') AS c6
		FROM stock_movements m ORDER BY m.created_at DESC LIMIT 4`) {
		kg := support.Kg(r.C3)
		a := activity{Time: support.DateTime(r.C6)}
		switch r.C1 {
		case "masuk":
			a.Title, a.Icon, a.Soft = "Penerimaan limbah di gudang", support.Icon("package", "size-[18px]"), "bg-blue-100 text-blue-700"
			a.Desc = fmt.Sprintf("No. %s • %s", r.C2, kg)
		case "keluar":
			a.Title, a.Icon, a.Soft = "Pengeluaran limbah dari gudang", support.Icon("upload", "size-[18px]"), "bg-orange-100 text-orange-600"
			a.Desc = fmt.Sprintf("No. %s • %s", r.C2, kg)
		default:
			a.Title, a.Icon, a.Soft = "Pemindahan stok antar lokasi", support.Icon("swap", "size-[18px]"), "bg-orange-100 text-orange-600"
			a.Desc = fmt.Sprintf("Dari %s ke %s • %s", r.C4, r.C5, kg)
		}
		acts = append(acts, a)
	}

	cells, count := fetch(&errs, specStok, q, page, per)
	links, from, to := pager("/", q, page, per, count)

	tile := func(title, desc, path, tileCls, soft, icon string) quickAction {
		return quickAction{Title: title, Desc: desc, URL: path, Tile: tileCls, Soft: soft, Icon: support.Icon(icon, "size-[18px]")}
	}
	blueTile, blueSoft := "bg-blue-50 border-blue-100", "bg-blue-100 text-blue-700"
	orgTile, orgSoft := "bg-orange-50 border-orange-100", "bg-orange-100 text-orange-600"
	yelTile, yelSoft := "bg-yellow-50 border-yellow-200", "bg-yellow-100 text-amber-500"
	quick := []quickAction{
		tile("Tambah Limbah", "Input stok baru", "/stok/tambah", blueTile, blueSoft, "plus"),
		tile("Barang Masuk", "Catat penerimaan", "/mutasi/tambah?tipe=masuk", blueTile, blueSoft, "download"),
		tile("Barang Keluar", "Catat pengiriman", "/mutasi/tambah?tipe=keluar", orgTile, orgSoft, "upload"),
		tile("Pindah Stok", "Antar lokasi", "/mutasi/tambah?tipe=pindah", yelTile, yelSoft, "swap"),
		tile("Buat Manifest", "Dokumen limbah", "/dokumen/tambah", blueTile, blueSoft, "file"),
		tile("Buat Laporan", "Rekap bulanan", "/stok", blueTile, blueSoft, "chart"),
	}

	if !userPerms(ctx).Write {
		kept := make([]quickAction, 0, len(quick))
		for _, a := range quick {
			if !strings.Contains(a.URL, "/tambah") {
				kept = append(kept, a)
			}
		}
		quick = kept
	}

	data := base(&errs, "dashboard", "Dashboard", "Selamat datang di Sistem Manajemen Limbah", q)
	applyUser(ctx, data)
	data["Stats"] = stats
	data["Capacity"] = capacity
	data["Activities"] = acts
	data["Headers"] = specStok.Headers
	data["Rows"] = cells
	data["Total"] = count
	data["From"] = from
	data["To"] = to
	data["Pages"] = links
	data["Quick"] = quick
	data["IconWarehouse"] = support.Icon("warehouse", "size-5 text-blue-700")
	data["IconZap"] = support.Icon("zap", "size-5 text-blue-700")
	data["IconBellBlue"] = support.Icon("bell", "size-5 text-blue-700")
	data["IconList"] = support.Icon("list", "size-5 text-blue-700")
	data["IconArrow"] = support.Icon("arrow-right", "size-3.5")
	data["IconPlus"] = support.Icon("plus", "size-4")
	data["Errors"] = errs
	return ctx.Response().View().Make("dashboard.tmpl", data)
}
