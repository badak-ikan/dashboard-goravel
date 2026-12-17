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
	Source   string // "warehouses" | "stocks": opsi diambil dari database
}

type formSpec struct {
	Key         string
	Title       string
	Table       string
	Path        string
	Fields      []field
	NomorField  string // diisi otomatis bila dikosongkan
	NomorPrefix string
	Stamp       bool // isi kolom created_at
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
		Key: "stok", Title: "Stok Limbah", Table: "waste_stocks", Path: "/stok",
		Fields: []field{
			{Name: "kode", Label: "Kode Limbah", Type: "text", Required: true},
			{Name: "kategori", Label: "Kategori", Type: "select", Required: true, Opts: so("B3", "Non-B3")},
			{Name: "jenis", Label: "Jenis Limbah", Type: "text", Required: true},
			{Name: "stok_kg", Label: "Stok (kg)", Type: "number", Required: true},
			{Name: "lokasi", Label: "Lokasi (Gudang)", Type: "select", Required: true, Source: "warehouses"},
			{Name: "status", Label: "Status", Type: "select", Required: true, Opts: so("Tersedia", "Proses", "Dijadwalkan")},
			{Name: "tanggal_masuk", Label: "Tanggal Masuk", Type: "date", Hint: "Dipakai untuk peringatan masa simpan limbah B3 (90 hari)."},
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
		fv := fieldView{Name: f.Name, Label: f.Label, Type: f.Type, Value: vals[f.Name], Hint: f.Hint, Required: f.Required}
		if f.Type == "select" {
			opts := append([]opt{}, f.Opts...)
			switch f.Source {
			case "warehouses":
				for _, r := range rows(errs, "SELECT kode AS c1, nama AS c2 FROM warehouses ORDER BY kode") {
					opts = append(opts, opt{V: r.C1, L: r.C1 + " — " + r.C2})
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

func routeID(ctx http.Context) (int64, bool) {
	id, err := strconv.ParseInt(ctx.Request().Route("id"), 10, 64)
	return id, err == nil && id > 0
}

// ---------- tambah ----------

func (c *CrudController) Tambah(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		return render(ctx, spec, "Tambah "+spec.Title, "Isi data di bawah, lalu klik Simpan.", spec.Path+"/tambah", map[string]string{}, nil)
	}
}

func (c *CrudController) Simpan(key string) func(ctx http.Context) http.Response {
	return func(ctx http.Context) http.Response {
		spec := formSpecs[key]
		vals := collect(ctx, spec)
		if errs := validate(spec, vals); len(errs) > 0 {
			return render(ctx, spec, "Tambah "+spec.Title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, errs)
		}
		if msg := docApproveBlock(ctx, key, vals, 0); msg != "" {
			return render(ctx, spec, "Tambah "+spec.Title, "Periksa isian yang ditandai.", spec.Path+"/tambah", vals, []string{msg})
		}
		if spec.NomorField != "" && vals[spec.NomorField] == "" {
			vals[spec.NomorField] = autoNomor(spec.NomorPrefix)
		}
		cols, marks, args := buildArgs(spec, vals)
		if spec.Stamp {
			cols = append(cols, "created_at")
			marks = append(marks, "NOW()")
		}
		sql := "INSERT INTO " + spec.Table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")"
		if _, err := facades.Orm().Query().Exec(sql, args...); err != nil {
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
		args = append(args, id)
		sql := "UPDATE " + spec.Table + " SET " + strings.Join(sets, ", ") + " WHERE id = ?"
		if _, err := facades.Orm().Query().Exec(sql, args...); err != nil {
			return render(ctx, spec, "Ubah "+spec.Title, "Perubahan belum tersimpan.", action, vals, []string{dbMessage(err)})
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
