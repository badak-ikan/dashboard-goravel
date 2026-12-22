-- Cadangan manual untuk membuat tabel master limbah (jalankan hanya jika
-- tidak memakai "artisan migrate"). Aman dijalankan berulang kali.
CREATE TABLE IF NOT EXISTS waste_masters (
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
);

CREATE UNIQUE INDEX IF NOT EXISTS waste_masters_kode_lower_unique ON waste_masters (LOWER(kode));

INSERT INTO waste_masters (kode, nama, kategori, status)
SELECT 'LM-' || LPAD(CAST(ROW_NUMBER() OVER (ORDER BY t.jenis) AS TEXT), 3, '0'), t.jenis, t.kategori, 'Aktif'
FROM (
    SELECT MIN(TRIM(jenis)) AS jenis, MIN(kategori) AS kategori FROM waste_stocks
    WHERE jenis IS NOT NULL AND TRIM(jenis) <> ''
    GROUP BY LOWER(TRIM(jenis))
) t
ON CONFLICT DO NOTHING;
