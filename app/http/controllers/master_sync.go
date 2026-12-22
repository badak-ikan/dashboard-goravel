package controllers

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"goravel/app/facades"
)

var (
	mastersMu    sync.Mutex
	mastersReady bool
	kodePattern  = regexp.MustCompile(`^(.*?)(\d+)$`)
)

// ensureMasters menyiapkan dan menyelaraskan Master Limbah secara otomatis:
//
//  1. membuat tabel waste_masters bila belum ada (tidak perlu menjalankan SQL manual);
//  2. menggabungkan master kembar (nama sama, beda huruf besar/kecil);
//  3. membuat master baru untuk setiap jenis limbah di stok yang belum punya master;
//  4. menyeragamkan penulisan jenis di stok (huruf besar/kecil, spasi) mengikuti nama master.
//
// Aman dipanggil berulang kali. Kategori stok yang sudah ada tidak diubah.
func ensureMasters(errs *[]string) {
	mastersMu.Lock()
	defer mastersMu.Unlock()
	q := facades.Orm().Query()

	if !mastersReady {
		if _, err := q.Exec(`CREATE TABLE IF NOT EXISTS waste_masters (
			id BIGSERIAL PRIMARY KEY,
			kode VARCHAR(30) NOT NULL,
			nama VARCHAR(150) NOT NULL,
			kategori VARCHAR(20) NOT NULL,
			kode_b3 VARCHAR(30) NULL,
			karakteristik VARCHAR(50) NULL,
			wujud VARCHAR(20) NULL,
			sumber VARCHAR(150) NULL,
			keterangan TEXT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'Aktif',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
			*errs = append(*errs, "Gagal menyiapkan tabel Master Limbah: "+err.Error())
			return
		}
		if _, err := q.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS waste_masters_kode_lower_unique ON waste_masters (LOWER(kode))`); err != nil {
			*errs = append(*errs, "Gagal menyiapkan indeks Master Limbah: "+err.Error())
			return
		}
		mastersReady = true
	}

	// master kembar (nama sama, beda huruf besar/kecil atau spasi): simpan yang kodenya
	// paling awal, hapus sisanya. Master kembar yang sudah diisi karakteristik, wujud,
	// dan seterusnya tidak dihapus otomatis supaya data tidak hilang.
	if _, err := q.Exec(`DELETE FROM waste_masters m USING waste_masters k
		WHERE LOWER(TRIM(m.nama)) = LOWER(TRIM(k.nama)) AND m.id > k.id
		AND COALESCE(TRIM(m.kode_b3), '') = '' AND COALESCE(TRIM(m.karakteristik), '') = ''
		AND COALESCE(TRIM(m.wujud), '') = '' AND COALESCE(TRIM(m.sumber), '') = ''
		AND COALESCE(TRIM(m.keterangan), '') = ''`); err != nil {
		*errs = append(*errs, "Gagal menggabungkan master kembar: "+err.Error())
		return
	}

	// jenis limbah di stok yang belum punya master -> dibuatkan master otomatis
	if _, err := q.Exec(`INSERT INTO waste_masters (kode, nama, kategori, status)
		SELECT CASE WHEN x.n < 1000 THEN 'LM-' || LPAD(CAST(x.n AS TEXT), 3, '0') ELSE 'LM-' || CAST(x.n AS TEXT) END,
			x.nama, x.kategori, 'Aktif'
		FROM (
			SELECT t.nama, t.kategori, base.mx + ROW_NUMBER() OVER (ORDER BY t.nama) AS n
			FROM (
				SELECT MIN(TRIM(jenis)) AS nama, MIN(kategori) AS kategori
				FROM waste_stocks
				WHERE jenis IS NOT NULL AND TRIM(jenis) <> '' AND kategori IS NOT NULL AND TRIM(kategori) <> ''
				GROUP BY LOWER(TRIM(jenis))
			) t
			CROSS JOIN (
				SELECT COALESCE(MAX(CAST(SUBSTRING(kode FROM '^LM-([0-9]+)$') AS INTEGER)), 0) AS mx FROM waste_masters
			) base
			WHERE NOT EXISTS (SELECT 1 FROM waste_masters m WHERE LOWER(TRIM(m.nama)) = LOWER(TRIM(t.nama)))
		) x
		ON CONFLICT DO NOTHING`); err != nil {
		*errs = append(*errs, "Gagal menyelaraskan Master Limbah dari stok: "+err.Error())
		return
	}

	// seragamkan penulisan jenis di stok mengikuti nama master
	if _, err := q.Exec(`UPDATE waste_stocks s SET jenis = m.nama
		FROM waste_masters m
		WHERE LOWER(TRIM(m.nama)) = LOWER(TRIM(s.jenis)) AND s.jenis <> m.nama`); err != nil {
		*errs = append(*errs, "Gagal menyeragamkan nama jenis di stok: "+err.Error())
	}
}

// nextKode membuat kode berikutnya secara berurutan dengan meneruskan pola kode
// terakhir di tabel (contoh LMB-007 -> LMB-008). Bila tabel masih kosong atau
// kode terakhir tidak berpola angka, dipakai awalan bawaan (fallback).
func nextKode(errs *[]string, table, fallback string) string {
	prefix, width := fallback, 3
	if last := rows(errs, "SELECT kode AS c1 FROM "+table+" WHERE kode IS NOT NULL AND TRIM(kode) <> '' ORDER BY id DESC LIMIT 1"); len(last) > 0 {
		if m := kodePattern.FindStringSubmatch(strings.TrimSpace(last[0].C1)); m != nil {
			prefix, width = m[1], len(m[2])
		}
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)
	var max int64
	for _, r := range rows(errs, "SELECT kode AS c1 FROM "+table+" WHERE kode LIKE ? ESCAPE '\\'", esc+"%") {
		if m := kodePattern.FindStringSubmatch(strings.TrimSpace(r.C1)); m != nil && m[1] == prefix {
			if n, err := strconv.ParseInt(m[2], 10, 64); err == nil && n > max {
				max = n
			}
		}
	}
	return fmt.Sprintf("%s%0*d", prefix, width, max+1)
}

func isDuplicateErr(err error) bool {
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "duplicate key") || strings.Contains(low, "unique")
}
