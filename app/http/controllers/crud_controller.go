package controllers

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"

	"goravel/app/facades"
	"goravel/app/support"
)

// CrudController menangani tambah, ubah, dan hapus data.
type CrudController struct{}

func NewCrudController() *CrudController {
	return &CrudController{}
}

// ---------- definisi form ----------

type opt struct{ V, L string }

type field struct {
	Name     string
	Label    string
	Type     string // text | number | date | select
	Required bool
	Hint     string
	Opts     []opt
	Source   string // "warehouses" | "stocks" | "masters": opsi diambil dari database
	Hidden   bool   // tidak tampil di form, nilainya diisi otomatis oleh sistem
}

type formSpec struct {
	Key         string
	Title       string
	Table       string
	Path        string
	Fields      []field
	NomorField  string // diisi otomatis bila dikosongkan
	NomorPrefix string
	Stamp       bool   // isi kolom created_at
	AutoKode    string // awalan kode otomatis untuk kolom "kode"; kosong bila tidak dipakai
}

type fieldView struct {
	Name, Label, Type, Value, Hint string
	Required                       bool
	Opts                           []opt
}

type userErr string

func (e userErr) Error() string { return string(e) }

func so(vals ...string) []opt {
	out := make([]opt, 0, len(vals))
	for _, v := range vals {
		out = append(out, opt{V: v, L: v})
	}
	return out
}

var formSpecs = map[string]formSpec{
	"stok": {
		Key: "stok", Title: "Stok Limbah", Table: "waste_stocks", Path: "/stok", AutoKode: "STK-",
		Fields: []field{
			{Name: "kode", Label: "Kode Limbah", Type: "text", Hidden: true},
			{Name: "kategori", Label: "Kategori", Type: "select", Hidden: true},
			{Name: "jenis", Label: "Jenis Limbah", Type: "select", Required: true, Source: "masters", Hint: "Pilih dari Master Limbah. Kategori (B3 / Non-B3) terisi otomatis. Jenis baru ditambahkan lewat menu Master Limbah."},
			{Name: "stok_kg", Label: "Stok (kg)", Type: "number", Required: true},
			{Name: "lokasi", Label: "Lokasi (Gudang)", Type: "select", Required: true, Source: "warehouses"},
			{Name: "status", Label: "Status", Type: "select", Required: true, Opts: so("Tersedia", "Proses", "Dijadwalkan")},
			{Name: "tanggal_masuk", Label: "Tanggal Masuk", Type: "date", Hint: "Dipakai untuk peringatan masa simpan limbah B3 (90 hari)."},
		},
	},
	"master-limbah": {
		Key: "master-limbah", Title: "Master Limbah", Table: "waste_masters", Path: "/master-limbah", AutoKode: "LM-",
		Fields: []field{
			{Name: "kode", Label: "Kode Master", Type: "text", Hidden: true},
			{Name: "nama", Label: "Nama / Jenis Limbah", Type: "text", Required: true},
			{Name: "kategori", Label: "Kategori", Type: "select", Required: true, Opts: so("B3", "Non-B3")},
			{Name: "kode_b3", Label: "Kode Limbah B3", Type: "text", Hint: "Opsional. Kode menurut regulasi, contoh: A102d."},
			{Name: "karakteristik", Label: "Karakteristik", Type: "select", Opts: so("Mudah Terbakar", "Beracun", "Korosif", "Reaktif", "Mudah Meledak", "Infeksius", "Tidak Berbahaya")},
			{Name: "wujud", Label: "Wujud", Type: "select", Opts: so("Padat", "Cair", "Gas", "Lumpur")},
			{Name: "sumber", Label: "Sumber Limbah", Type: "text", Hint: "Contoh: Proses produksi, Laboratorium, Perawatan mesin."},
			{Name: "keterangan", Label: "Keterangan", Type: "text"},
			{Name: "status", Label: "Status", Type: "select", Required: true, Opts: so("Aktif", "Nonaktif")},
		},
	},
	"gudang": {
		Key: "gudang", Title: "Gudang", Table: "warehouses", Path: "/gudang",
		Fields: []field{
			{Name: "kode", Label: "Kode Gudang", Type: "text", Required: true},
			{Name: "nama", Label: "Nama Gudang", Type: "text", Required: true},
			{Name: "kapasitas_kg", Label: "Kapasitas (kg)", Type: "number", Required: true},
		},
	},
	"transportasi": {
		Key: "transportasi", Title: "Transportasi", Table: "transports", Path: "/transportasi",
		NomorField: "nomor", NomorPrefix: "TRK",
		Fields: []field{
			{Name: "nomor", Label: "Nomor", Type: "text", Hint: "Kosongkan untuk dibuat otomatis."},
			{Name: "kendaraan", Label: "Kendaraan", Type: "text", Required: true},
			{Name: "driver", Label: "Driver", Type: "text"},
			{Name: "tujuan", Label: "Tujuan", Type: "text", Required: true},
			{Name: "kategori", Label: "Kategori", Type: "select", Required: true, Opts: so("B3", "Non-B3")},
			{Name: "berat_kg", Label: "Berat (kg)", Type: "number", Required: true},
			{Name: "tanggal", Label: "Tanggal", Type: "date", Required: true},
			{Name: "status", Label: "Status", Type: "select", Required: true, Opts: so("Dijadwalkan", "Dalam Perjalanan", "Selesai")},
		},
	},
	"dokumen": {
		Key: "dokumen", Title: "Dokumen", Table: "documents", Path: "/dokumen",
		NomorField: "nomor", NomorPrefix: "DOK", Stamp: true,
		Fields: []field{
			{Name: "nomor", Label: "Nomor", Type: "text", Hint: "Kosongkan untuk dibuat otomatis."},
			{Name: "judul", Label: "Judul", Type: "text", Required: true},
			{Name: "jenis", Label: "Jenis", Type: "text", Required: true, Hint: "Contoh: Manifest, Berita Acara."},
			{Name: "tanggal", Label: "Tanggal", Type: "date", Required: true},
			{Name: "status", Label: "Status", Type: "select", Required: true, Opts: so("Draft", "Perlu Tanda Tangan", "Selesai")},
		},
	},
	"mutasi": {
		Key: "mutasi", Title: "Barang Masuk & Keluar", Table: "stock_movements", Path: "/mutasi",
		NomorField: "nomor",
		Fields: []field{
			{Name: "tipe", Label: "Jenis Transaksi", Type: "select", Required: true, Opts: []opt{{"masuk", "Barang Masuk"}, {"keluar", "Barang Keluar"}, {"pindah", "Pindah Stok"}}},
			{Name: "waste_stock_id", Label: "Limbah", Type: "select", Required: true, Source: "stocks"},
			{Name: "jumlah_kg", Label: "Jumlah (kg)", Type: "number", Hint: "Wajib untuk barang masuk dan keluar. Pada pindah stok, seluruh stok limbah dipindahkan dan kolom ini diabaikan."},
			{Name: "tanggal", Label: "Tanggal", Type: "date", Required: true},
			{Name: "lokasi_tujuan", Label: "Gudang Tujuan", Type: "select", Source: "warehouses", Hint: "Wajib untuk pindah stok."},
			{Name: "nomor", Label: "Nomor", Type: "text", Hint: "Kosongkan untuk dibuat otomatis."},
		},
	},
}

// ---------- fungsi bantu ----------

func hasOpt(list []opt, v string) bool {
	for _, o := range list {
		if o.V == v {
			return true
		}
	}
	return false
}

func parseNum(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
}

func numVal(f float64) any {
	f = math.Round(f*1000) / 1000
	if f == math.Trunc(f) {
		return int64(f)
	}
	return f
}

func autoNomor(prefix string) string {
	return prefix + "-" + time.Now().Format("20060102-150405")
}

func flash(ctx http.Context, path, kind, msg string) http.Response {
	return ctx.Response().Redirect(303, path+"?"+kind+"="+url.QueryEscape(msg))
}

func dbMessage(err error) string {
	var ue userErr
	if errors.As(err, &ue) {
		return string(ue)
	}
	m := err.Error()
	low := strings.ToLower(m)
	if strings.Contains(low, "duplicate key") || strings.Contains(low, "unique") {
		return "Data dengan kode atau nomor yang sama sudah ada."
	}
	return "Gagal menyimpan ke database: " + m
}

func collect(ctx http.Context, spec formSpec) map[string]string {
	vals := make(map[string]string, len(spec.Fields))
	for _, f := range spec.Fields {
		vals[f.Name] = strings.TrimSpace(ctx.Request().Input(f.Name, ""))
	}
	return vals
}

func validate(spec formSpec, vals map[string]string) []string {
	var errs []string
	for _, f := range spec.Fields {
		v := vals[f.Name]
		if v == "" {
			if f.Required {
				errs = append(errs, f.Label+" wajib diisi.")
			}
			continue
		}
		switch f.Type {
		case "select":
			if spec.Key == "master-limbah" && f.Source == "" && !hasOpt(f.Opts, v) {
				errs = append(errs, f.Label+" tidak valid.")
			}
		case "number":
			n, err := parseNum(v)
			if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
				errs = append(errs, f.Label+" harus berupa angka 0 atau lebih.")
			}
		case "date":
			if _, err := time.Parse("2006-01-02", v); err != nil {
				errs = append(errs, f.Label+" tidak valid.")
			}
		}
	}
	return errs
}

// cols menyusun kolom, penanda parameter, dan nilai untuk INSERT/UPDATE.
func buildArgs(spec formSpec, vals map[string]string) (cols, marks []string, args []any) {
	for _, f := range spec.Fields {
		v := vals[f.Name]
		cols = append(cols, f.Name)
		switch f.Type {
		case "number":
			marks = append(marks, "?")
			if v == "" {
				args = append(args, nil)
			} else {
				n, _ := parseNum(v)
				args = append(args, numVal(n))
			}
		case "date":
			marks = append(marks, "CAST(? AS DATE)")
			if v == "" {
				args = append(args, nil)
			} else {
				args = append(args, v)
			}
		default:
			marks = append(marks, "?")
			if v == "" {
				args = append(args, nil)
			} else {
				args = append(args, v)
			}
		}
	}
	return
}

func loadValues(errs *[]string, spec formSpec, id int64) (map[string]string, bool) {
	sel := make([]string, 0, len(spec.Fields))
	for i, f := range spec.Fields {
		expr := "COALESCE(CAST(" + f.Name + " AS TEXT), '')"
		if f.Type == "date" {
			expr = "COALESCE(TO_CHAR(" + f.Name + ", 'YYYY-MM-DD'), '')"
		}
		sel = append(sel, fmt.Sprintf("%s AS c%d", expr, i+1))
	}
	r := rows(errs, "SELECT "+strings.Join(sel, ", ")+" FROM "+spec.Table+" WHERE id = ?", id)
	if len(r) == 0 {
		return nil, false
	}
	cols := r[0].cols()
	vals := make(map[string]string, len(spec.Fields))
	for i, f := range spec.Fields {
		vals[f.Name] = cols[i]
	}
	return vals, true
}

func buildViews(errs *[]string, spec formSpec, vals map[string]string) []fieldView {
	out := make([]fieldView, 0, len(spec.Fields))
	for _, f := range spec.Fields {
		if f.Hidden {
			continue
		}
		fv := fieldView{Name: f.Name, Label: f.Label, Type: f.Type, Value: vals[f.Name], Hint: f.Hint, Required: f.Required}
		if f.Type == "select" {
			opts := append([]opt{}, f.Opts...)
			switch f.Source {
			case "warehouses":
				for _, r := range rows(errs, "SELECT kode AS c1, nama AS c2 FROM warehouses ORDER BY kode") {
					opts = append(opts, opt{V: r.C1, L: r.C1 + " — " + r.C2})
				}
			case "masters":
				for _, r := range rows(errs, "SELECT nama AS c1, kode AS c2, kategori AS c3 FROM waste_masters WHERE status = 'Aktif' ORDER BY kode") {
					opts = append(opts, opt{V: r.C1, L: fmt.Sprintf("%s — %s (%s)", r.C2, r.C1, r.C3)})
				}
			case "stocks":
				for _, r := range rows(errs, "SELECT CAST(id AS TEXT) AS c1, kode AS c2, jenis AS c3, CAST(stok_kg AS TEXT) AS c4, COALESCE(lokasi, '') AS c5 FROM waste_stocks ORDER BY kode") {
					opts = append(opts, opt{V: r.C1, L: fmt.Sprintf("%s — %s (%s, %s)", r.C2, r.C3, support.Kg(r.C4), r.C5)})
				}
			}
			if fv.Value != "" && !hasOpt(opts, fv.Value) {
				opts = append([]opt{{V: fv.Value, L: fv.Value}}, opts...)
			}
			fv.Opts = opts
		}
		out = append(out, fv)
	}
	return out
}

func render(ctx http.Context, spec formSpec, title, subtitle, action string, vals map[string]string, formErrs []string) http.Response {
	var dbErrs []string
	if spec.Key == "stok" || spec.Key == "master-limbah" {
		ensureMasters(&dbErrs)
	}
	data := base(&dbErrs, spec.Key, title, subtitle, "")
	applyUser(ctx, data)
	fields := buildViews(&dbErrs, spec, vals)
	if spec.Key == "dokumen" && !userPerms(ctx).Approve {
		// staf tidak bisa memilih status "Selesai"
		for i := range fields {
			if fields[i].Name != "status" {
				continue
			}
			keep := make([]opt, 0, len(fields[i].Opts))
			for _, o := range fields[i].Opts {
				if o.V != "Selesai" || fields[i].Value == "Selesai" {
					keep = append(keep, o)
				}
			}
			fields[i].Opts = keep
		}
	}
	data["Fields"] = fields
	data["Action"] = action
	data["Back"] = spec.Path
	data["FormErrors"] = formErrs
	data["Errors"] = dbErrs
	return ctx.Response().View().Make("form.tmpl", data)
}

// domainCheck memeriksa aturan antar-data yang tidak bisa dicek per kolom.
//
//	stok          : jenis limbah harus ada di Master Limbah; kategori diambil dari master.
//	master-limbah : nama limbah tidak boleh kembar.
//
// Mengembalikan pesan kesalahan, atau "" bila lolos.
func domainCheck(key string, vals map[string]string, id int64) string {
	var errs []string
	switch key {
	case "stok":
		ensureMasters(&errs)
		r := rows(&errs, "SELECT kategori AS c1, status AS c2 FROM waste_masters WHERE LOWER(TRIM(nama)) = LOWER(TRIM(?)) ORDER BY id LIMIT 1", vals["jenis"])
		if len(errs) > 0 {
			return "Gagal memeriksa Master Limbah: " + errs[0]
		}
		if len(r) == 0 {
			return "Jenis limbah \"" + vals["jenis"] + "\" belum ada di Master Limbah. Tambahkan dulu lewat menu Master Limbah."
		}
		if r[0].C2 != "Aktif" {
			// master nonaktif hanya boleh bila jenis stok ini tidak diubah
			same := id > 0 && scalar(&errs, "SELECT COUNT(*) AS total FROM waste_stocks WHERE id = ? AND LOWER(TRIM(jenis)) = LOWER(TRIM(?))", id, vals["jenis"]) > 0
			if !same {
				return "Master untuk jenis limbah ini berstatus Nonaktif. Aktifkan dulu di Master Limbah."
			}
		}
		vals["kategori"] = r[0].C1
	case "master-limbah":
		if scalar(&errs, "SELECT COUNT(*) AS total FROM waste_masters WHERE LOWER(TRIM(nama)) = LOWER(TRIM(?)) AND id <> ?", vals["nama"], id) > 0 {
			return "Nama limbah sudah ada di Master Limbah."
		}
	}
	if len(errs) > 0 {
		return "Gagal memeriksa data: " + errs[0]
	}
	return ""
}

// formDefaults: nilai awal yang sudah terisi di form tambah.
func formDefaults(key string) map[string]string {
	switch key {
	case "stok":
		return map[string]string{"status": "Tersedia", "tanggal_masuk": time.Now().Format("2006-01-02")}
	case "master-limbah":
		return map[string]string{"status": "Aktif"}
	}
	return map[string]string{}
}

func hasHidden(spec formSpec) bool {
	for _, f := range spec.Fields {
		if f.Hidden {
			return true
		}
	}
	return false
}

func routeID(ctx http.Context) (int64, bool) {
	id, err := strconv.ParseInt(ctx.Request().Route("id"), 10, 64)
	return id, err == nil && id > 0
}

// ---------- tambah ----------

func (c *CrudController) Tambah(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		info := "Isi data di bawah, lalu klik Simpan."
		if spec.AutoKode != "" {
			info += " Kode dibuat otomatis."
		}
		return render(ctx, spec, "Tambah "+spec.Title, info, spec.Path+"/tambah", formDefaults(key), nil)
	}
}

func (c *CrudController) Simpan(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		vals := collect(ctx, spec)
		if errs := validate(spec, vals); len(errs) > 0 {
			return render(ctx, spec, "Tambah "+spec.Title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, errs)
		}
		if msg := domainCheck(key, vals, 0); msg != "" {
			return render(ctx, spec, "Tambah "+spec.Title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, []string{msg})
		}
		if msg := docApproveBlock(ctx, key, vals, 0); msg != "" {
			return render(ctx, spec, "Tambah "+spec.Title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, []string{msg})
		}
		if spec.NomorField != "" && vals[spec.NomorField] == "" {
			vals[spec.NomorField] = autoNomor(spec.NomorPrefix)
		}
		var err error
		for try := 0; try < 3; try++ {
			if spec.AutoKode != "" {
				var kerrs []string
				vals["kode"] = nextKode(&kerrs, spec.Table, spec.AutoKode)
				if len(kerrs) > 0 {
					return render(ctx, spec, "Tambah "+spec.Title, "Data belum tersimpan.", spec.Path+"/tambah", vals, []string{"Gagal membuat kode otomatis: " + kerrs[0]})
				}
			}
			cols, marks, args := buildArgs(spec, vals)
			if spec.Stamp {
				cols = append(cols, "created_at")
				marks = append(marks, "NOW()")
			}
			sql := "INSERT INTO " + spec.Table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")"
			_, err = facades.Orm().Query().Exec(sql, args...)
			// kode kembar (dua orang menyimpan bersamaan): buat kode baru lalu coba lagi
			if err == nil || spec.AutoKode == "" || !isDuplicateErr(err) {
				break
			}
		}
		if err != nil {
			return render(ctx, spec, "Tambah "+spec.Title, "Data belum tersimpan.", spec.Path+"/tambah", vals, []string{dbMessage(err)})
		}
		return flash(ctx, spec.Path, "ok", "Data berhasil ditambahkan.")
	}
}

// ---------- ubah ----------

func (c *CrudController) Ubah(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		id, ok := routeID(ctx)
		if !ok {
			return flash(ctx, spec.Path, "gagal", "Data tidak ditemukan.")
		}
		var errs []string
		vals, found := loadValues(&errs, spec, id)
		if !found {
			return flash(ctx, spec.Path, "gagal", "Data tidak ditemukan.")
		}
		return render(ctx, spec, "Ubah "+spec.Title, "Ubah data lalu klik Simpan.", fmt.Sprintf("%s/ubah/%d", spec.Path, id), vals, errs)
	}
}

func (c *CrudController) Perbarui(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		id, ok := routeID(ctx)
		if !ok {
			return flash(ctx, spec.Path, "gagal", "Data tidak ditemukan.")
		}
		action := fmt.Sprintf("%s/ubah/%d", spec.Path, id)
		vals := collect(ctx, spec)
		if errs := validate(spec, vals); len(errs) > 0 {
			return render(ctx, spec, "Ubah "+spec.Title, "Periksa isian yang ditandai.", action, vals, errs)
		}
		if hasHidden(spec) {
			var herrs []string
			if old, found := loadValues(&herrs, spec, id); found {
				for _, f := range spec.Fields {
					if f.Hidden && vals[f.Name] == "" {
						vals[f.Name] = old[f.Name]
					}
				}
			}
			if spec.AutoKode != "" && vals["kode"] == "" {
				vals["kode"] = nextKode(&herrs, spec.Table, spec.AutoKode)
			}
		}
		if msg := domainCheck(key, vals, id); msg != "" {
			return render(ctx, spec, "Ubah "+spec.Title, "Periksa isian yang ditandai.", action, vals, []string{msg})
		}
		if msg := docApproveBlock(ctx, key, vals, id); msg != "" {
			return render(ctx, spec, "Ubah "+spec.Title, "Periksa isian yang ditandai.", action, vals, []string{msg})
		}
		if spec.NomorField != "" && vals[spec.NomorField] == "" {
			vals[spec.NomorField] = autoNomor(spec.NomorPrefix)
		}
		cols, marks, args := buildArgs(spec, vals)
		sets := make([]string, 0, len(cols))
		for i := range cols {
			sets = append(sets, cols[i]+" = "+marks[i])
		}
		oldNama := ""
		if key == "master-limbah" {
			var oerrs []string
			if o := rows(&oerrs, "SELECT nama AS c1 FROM waste_masters WHERE id = ?", id); len(o) > 0 {
				oldNama = o[0].C1
			}
		}
		args = append(args, id)
		sql := "UPDATE " + spec.Table + " SET " + strings.Join(sets, ", ") + " WHERE id = ?"
		if _, err := facades.Orm().Query().Exec(sql, args...); err != nil {
			return render(ctx, spec, "Ubah "+spec.Title, "Perubahan belum tersimpan.", action, vals, []string{dbMessage(err)})
		}
		// nama atau kategori master berubah: stok yang memakai master ini ikut diperbarui
		if oldNama != "" {
			if _, err := facades.Orm().Query().Exec("UPDATE waste_stocks SET jenis = ?, kategori = ? WHERE LOWER(TRIM(jenis)) = LOWER(TRIM(?))", vals["nama"], vals["kategori"], oldNama); err != nil {
				return render(ctx, spec, "Ubah "+spec.Title, "Master tersimpan, tetapi stok terkait belum diperbarui.", action, vals, []string{dbMessage(err)})
			}
		}
		return flash(ctx, spec.Path, "ok", "Data berhasil diperbarui.")
	}
}

// ---------- hapus ----------

func (c *CrudController) Hapus(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		id, ok := routeID(ctx)
		if !ok {
			return flash(ctx, spec.Path, "gagal", "Data tidak ditemukan.")
		}
		var errs []string
		switch key {
		case "gudang":
			if scalar(&errs, "SELECT COUNT(*) AS total FROM waste_stocks s JOIN warehouses w ON w.kode = s.lokasi WHERE w.id = ?", id) > 0 {
				return flash(ctx, spec.Path, "gagal", "Gudang masih berisi stok limbah, pindahkan stoknya dulu.")
			}
		case "master-limbah":
			// master kembar (ada master lain dengan nama yang sama) boleh dihapus: stok tetap
			// terhubung ke master yang tersisa. Master tunggal yang dipakai stok dilindungi.
			kembar := scalar(&errs, "SELECT COUNT(*) AS total FROM waste_masters o JOIN waste_masters m ON LOWER(TRIM(o.nama)) = LOWER(TRIM(m.nama)) AND o.id <> m.id WHERE m.id = ?", id) > 0
			if !kembar && scalar(&errs, "SELECT COUNT(*) AS total FROM waste_stocks s JOIN waste_masters m ON LOWER(TRIM(m.nama)) = LOWER(TRIM(s.jenis)) WHERE m.id = ?", id) > 0 {
				return flash(ctx, spec.Path, "gagal", "Master ini dipakai oleh stok limbah. Ubah statusnya menjadi Nonaktif jika tidak dipakai lagi.")
			}
		case "stok":
			if scalar(&errs, "SELECT COUNT(*) AS total FROM stock_movements WHERE waste_stock_id = ?", id) > 0 {
				return flash(ctx, spec.Path, "gagal", "Stok ini punya riwayat barang masuk/keluar, jadi tidak bisa dihapus.")
			}
		}
		if len(errs) > 0 {
			return flash(ctx, spec.Path, "gagal", "Gagal memeriksa data: "+errs[0])
		}
		if _, err := facades.Orm().Query().Exec("DELETE FROM "+spec.Table+" WHERE id = ?", id); err != nil {
			return flash(ctx, spec.Path, "gagal", dbMessage(err))
		}
		return flash(ctx, spec.Path, "ok", "Data berhasil dihapus.")
	}
}

// ---------- barang masuk / keluar / pindah ----------

func (c *CrudController) MutasiForm(ctx http.Context) http.Response {
	spec := formSpecs["mutasi"]
	vals := map[string]string{
		"tipe":    ctx.Request().Query("tipe", "masuk"),
		"tanggal": time.Now().Format("2006-01-02"),
	}
	return render(ctx, spec, "Catat Barang Masuk & Keluar", "Stok limbah otomatis bertambah, berkurang, atau pindah gudang.", spec.Path+"/tambah", vals, nil)
}

func (c *CrudController) MutasiSimpan(ctx http.Context) http.Response {
	spec := formSpecs["mutasi"]
	vals := collect(ctx, spec)
	errs := validate(spec, vals)

	tipe := vals["tipe"]
	if tipe != "masuk" && tipe != "keluar" && tipe != "pindah" {
		errs = append(errs, "Jenis transaksi tidak valid.")
	}
	stockID, err := strconv.ParseInt(vals["waste_stock_id"], 10, 64)
	if err != nil && vals["waste_stock_id"] != "" {
		errs = append(errs, "Limbah tidak valid.")
	}
	var jumlah float64
	if tipe == "masuk" || tipe == "keluar" {
		jumlah, _ = parseNum(vals["jumlah_kg"])
		if jumlah <= 0 {
			errs = append(errs, "Jumlah (kg) harus lebih dari 0.")
		}
	}
	if tipe == "pindah" && vals["lokasi_tujuan"] == "" {
		errs = append(errs, "Gudang tujuan wajib diisi untuk pindah stok.")
	}
	title := "Catat Barang Masuk & Keluar"
	if len(errs) > 0 {
		return render(ctx, spec, title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, errs)
	}

	prefix := map[string]string{"masuk": "MSK", "keluar": "KLR", "pindah": "PDH"}[tipe]
	nomor := vals["nomor"]
	if nomor == "" {
		nomor = autoNomor(prefix)
	}

	txErr := facades.Orm().Transaction(func(tx orm.Query) error {
		var r []rawRow
		if err := tx.Raw("SELECT CAST(stok_kg AS TEXT) AS c1, COALESCE(lokasi, '') AS c2 FROM waste_stocks WHERE id = ? FOR UPDATE", stockID).Scan(&r); err != nil {
			return err
		}
		if len(r) == 0 {
			return userErr("Stok limbah tidak ditemukan.")
		}
		stok, _ := parseNum(r[0].C1)
		lokasi := r[0].C2

		var asal, tujuan any
		switch tipe {
		case "masuk":
			tujuan = lokasi
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok+jumlah), stockID); err != nil {
				return err
			}
		case "keluar":
			if jumlah > stok {
				return userErr("Jumlah melebihi stok tersedia (" + support.Kg(r[0].C1) + ").")
			}
			asal = lokasi
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok-jumlah), stockID); err != nil {
				return err
			}
		case "pindah":
			if vals["lokasi_tujuan"] == lokasi {
				return userErr("Gudang tujuan sama dengan lokasi asal.")
			}
			jumlah = stok
			asal = lokasi
			tujuan = vals["lokasi_tujuan"]
			if _, err := tx.Exec("UPDATE waste_stocks SET lokasi = ? WHERE id = ?", vals["lokasi_tujuan"], stockID); err != nil {
				return err
			}
		}

		_, err := tx.Exec("INSERT INTO stock_movements (nomor, tipe, waste_stock_id, jumlah_kg, tanggal, lokasi_asal, lokasi_tujuan, created_at) VALUES (?, ?, ?, ?, CAST(? AS DATE), ?, ?, NOW())",
			nomor, tipe, stockID, numVal(jumlah), vals["tanggal"], asal, tujuan)
		return err
	})
	if txErr != nil {
		return render(ctx, spec, title, "Transaksi belum tersimpan.", spec.Path+"/tambah", vals, []string{dbMessage(txErr)})
	}
	return flash(ctx, spec.Path, "ok", "Transaksi berhasil dicatat dan stok sudah diperbarui.")
}

// ---------- ubah transaksi barang masuk / keluar / pindah (khusus Administrator) ----------

func (c *CrudController) MutasiUbah(ctx http.Context) http.Response {
	spec := formSpecs["mutasi"]
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, spec.Path, "gagal", "Transaksi tidak ditemukan.")
	}
	var errs []string
	r := rows(&errs, `SELECT tipe AS c1, CAST(waste_stock_id AS TEXT) AS c2, CAST(jumlah_kg AS TEXT) AS c3,
		COALESCE(TO_CHAR(tanggal, 'YYYY-MM-DD'), '') AS c4, COALESCE(lokasi_tujuan, '') AS c5, COALESCE(nomor, '') AS c6
		FROM stock_movements WHERE id = ?`, id)
	if len(r) == 0 {
		return flash(ctx, spec.Path, "gagal", "Transaksi tidak ditemukan.")
	}
	vals := map[string]string{"tipe": r[0].C1, "waste_stock_id": r[0].C2, "tanggal": r[0].C4, "nomor": r[0].C6}
	if n, err := parseNum(r[0].C3); err == nil {
		vals["jumlah_kg"] = strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64)
	}
	if r[0].C1 == "pindah" {
		vals["lokasi_tujuan"] = r[0].C5
	}
	return render(ctx, spec, "Ubah "+spec.Title,
		"Stok disesuaikan otomatis: dampak transaksi lama dibatalkan, lalu dampak transaksi baru diterapkan.",
		fmt.Sprintf("%s/ubah/%d", spec.Path, id), vals, errs)
}

func (c *CrudController) MutasiPerbarui(ctx http.Context) http.Response {
	spec := formSpecs["mutasi"]
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, spec.Path, "gagal", "Transaksi tidak ditemukan.")
	}
	action := fmt.Sprintf("%s/ubah/%d", spec.Path, id)
	title := "Ubah " + spec.Title
	vals := collect(ctx, spec)
	errs := validate(spec, vals)

	tipe := vals["tipe"]
	if tipe != "masuk" && tipe != "keluar" && tipe != "pindah" {
		errs = append(errs, "Jenis transaksi tidak valid.")
	}
	newStock, err := strconv.ParseInt(vals["waste_stock_id"], 10, 64)
	if err != nil && vals["waste_stock_id"] != "" {
		errs = append(errs, "Limbah tidak valid.")
	}
	var jumlah float64
	if tipe == "masuk" || tipe == "keluar" {
		jumlah, _ = parseNum(vals["jumlah_kg"])
		if jumlah <= 0 {
			errs = append(errs, "Jumlah (kg) harus lebih dari 0.")
		}
	}
	if tipe == "pindah" && vals["lokasi_tujuan"] == "" {
		errs = append(errs, "Gudang tujuan wajib diisi untuk pindah stok.")
	}
	if len(errs) > 0 {
		return render(ctx, spec, title, "Periksa isian yang ditandai.", action, vals, errs)
	}

	txErr := facades.Orm().Transaction(func(tx orm.Query) error {
		var old []rawRow
		if err := tx.Raw(`SELECT tipe AS c1, CAST(waste_stock_id AS TEXT) AS c2, CAST(jumlah_kg AS TEXT) AS c3,
			COALESCE(lokasi_asal, '') AS c4, COALESCE(nomor, '') AS c5 FROM stock_movements WHERE id = ? FOR UPDATE`, id).Scan(&old); err != nil {
			return err
		}
		if len(old) == 0 {
			return userErr("Transaksi tidak ditemukan.")
		}
		oldTipe, oldAsal := old[0].C1, old[0].C4
		oldStock, _ := strconv.ParseInt(old[0].C2, 10, 64)
		oldJumlah, _ := parseNum(old[0].C3)
		nomor := vals["nomor"]
		if nomor == "" {
			nomor = old[0].C5
		}
		if nomor == "" {
			nomor = autoNomor(map[string]string{"masuk": "MSK", "keluar": "KLR", "pindah": "PDH"}[tipe])
		}

		// kunci kedua stok (urut id supaya tidak saling menunggu)
		var lock []rawRow
		if err := tx.Raw("SELECT CAST(id AS TEXT) AS c1 FROM waste_stocks WHERE id IN (?, ?) ORDER BY id FOR UPDATE", oldStock, newStock).Scan(&lock); err != nil {
			return err
		}

		current := func(sid int64) (float64, string, error) {
			var r []rawRow
			if err := tx.Raw("SELECT CAST(stok_kg AS TEXT) AS c1, COALESCE(lokasi, '') AS c2 FROM waste_stocks WHERE id = ?", sid).Scan(&r); err != nil {
				return 0, "", err
			}
			if len(r) == 0 {
				return 0, "", userErr("Stok limbah tidak ditemukan.")
			}
			s, _ := parseNum(r[0].C1)
			return s, r[0].C2, nil
		}

		// 1) batalkan dampak transaksi lama
		stok, _, err := current(oldStock)
		if err != nil {
			return err
		}
		switch oldTipe {
		case "masuk":
			if oldJumlah > stok+0.0005 {
				return userErr("Perubahan ditolak: stok limbah lama akan menjadi negatif karena barang masuk ini sudah terpakai.")
			}
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok-oldJumlah), oldStock); err != nil {
				return err
			}
		case "keluar":
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok+oldJumlah), oldStock); err != nil {
				return err
			}
		case "pindah":
			if oldAsal != "" {
				if _, err := tx.Exec("UPDATE waste_stocks SET lokasi = ? WHERE id = ?", oldAsal, oldStock); err != nil {
					return err
				}
			}
		}

		// 2) terapkan dampak transaksi baru
		stok, lokasi, err := current(newStock)
		if err != nil {
			return err
		}
		var asal, tujuan any
		switch tipe {
		case "masuk":
			tujuan = lokasi
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok+jumlah), newStock); err != nil {
				return err
			}
		case "keluar":
			if jumlah > stok+0.0005 {
				return userErr("Jumlah melebihi stok tersedia (" + support.Kg(strconv.FormatFloat(stok, 'f', -1, 64)) + ").")
			}
			asal = lokasi
			if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok-jumlah), newStock); err != nil {
				return err
			}
		case "pindah":
			if vals["lokasi_tujuan"] == lokasi {
				return userErr("Gudang tujuan sama dengan lokasi asal.")
			}
			jumlah = stok
			asal = lokasi
			tujuan = vals["lokasi_tujuan"]
			if _, err := tx.Exec("UPDATE waste_stocks SET lokasi = ? WHERE id = ?", vals["lokasi_tujuan"], newStock); err != nil {
				return err
			}
		}

		_, err = tx.Exec(`UPDATE stock_movements SET nomor = ?, tipe = ?, waste_stock_id = ?, jumlah_kg = ?,
			tanggal = CAST(? AS DATE), lokasi_asal = ?, lokasi_tujuan = ? WHERE id = ?`,
			nomor, tipe, newStock, numVal(jumlah), vals["tanggal"], asal, tujuan, id)
		return err
	})
	if txErr != nil {
		return render(ctx, spec, title, "Perubahan belum tersimpan.", action, vals, []string{dbMessage(txErr)})
	}
	return flash(ctx, spec.Path, "ok", "Transaksi berhasil diubah dan stok sudah disesuaikan.")
}

// MutasiHapus menghapus satu transaksi (khusus Administrator) dan membatalkan
// dampaknya pada stok: masuk dikurangi, keluar dikembalikan, pindah dikembalikan
// ke gudang asal.
func (c *CrudController) MutasiHapus(ctx http.Context) http.Response {
	spec := formSpecs["mutasi"]
	id, ok := routeID(ctx)
	if !ok {
		return flash(ctx, spec.Path, "gagal", "Transaksi tidak ditemukan.")
	}
	txErr := facades.Orm().Transaction(func(tx orm.Query) error {
		var old []rawRow
		if err := tx.Raw(`SELECT tipe AS c1, CAST(waste_stock_id AS TEXT) AS c2, CAST(jumlah_kg AS TEXT) AS c3,
			COALESCE(lokasi_asal, '') AS c4 FROM stock_movements WHERE id = ? FOR UPDATE`, id).Scan(&old); err != nil {
			return err
		}
		if len(old) == 0 {
			return userErr("Transaksi tidak ditemukan.")
		}
		tipe, asal := old[0].C1, old[0].C4
		sid, _ := strconv.ParseInt(old[0].C2, 10, 64)
		jumlah, _ := parseNum(old[0].C3)

		var st []rawRow
		if err := tx.Raw("SELECT CAST(stok_kg AS TEXT) AS c1 FROM waste_stocks WHERE id = ? FOR UPDATE", sid).Scan(&st); err != nil {
			return err
		}
		if len(st) > 0 {
			stok, _ := parseNum(st[0].C1)
			switch tipe {
			case "masuk":
				if jumlah > stok+0.0005 {
					return userErr("Tidak bisa dihapus: stok limbah akan menjadi negatif karena barang masuk ini sudah terpakai.")
				}
				if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok-jumlah), sid); err != nil {
					return err
				}
			case "keluar":
				if _, err := tx.Exec("UPDATE waste_stocks SET stok_kg = ? WHERE id = ?", numVal(stok+jumlah), sid); err != nil {
					return err
				}
			case "pindah":
				if asal != "" {
					if _, err := tx.Exec("UPDATE waste_stocks SET lokasi = ? WHERE id = ?", asal, sid); err != nil {
						return err
					}
				}
			}
		}
		_, err := tx.Exec("DELETE FROM stock_movements WHERE id = ?", id)
		return err
	})
	if txErr != nil {
		return flash(ctx, spec.Path, "gagal", dbMessage(txErr))
	}
	return flash(ctx, spec.Path, "ok", "Transaksi dihapus dan stok sudah dikembalikan.")
}
