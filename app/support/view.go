package support

import (
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"
)

var iconPaths = map[string]string{
	"home":           "m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z|M9 22V12h6v10",
	"package":        "M11 21.73a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73z|M12 22V12|m3.3 7 8.7 5 8.7-5|m7.5 4.27 9 5.15",
	"truck":          "M14 18V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v11a1 1 0 0 0 1 1h2|M15 18H9|M19 18h2a1 1 0 0 0 1-1v-3.65a1 1 0 0 0-.22-.624l-3.48-4.35A1 1 0 0 0 17.52 8H14|c:17,18,2|c:7,18,2",
	"warehouse":      "M22 8.35V20a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8.35A2 2 0 0 1 3.26 6.5l8-3.2a2 2 0 0 1 1.48 0l8 3.2A2 2 0 0 1 22 8.35Z|M6 18h12|M6 14h12|M6 10h12",
	"swap":           "M8 3 4 7l4 4|M4 7h16|m16 21 4-4-4-4|M20 17H4",
	"file":           "M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z|M14 2v4a2 2 0 0 0 2 2h4|M10 9H8|M16 13H8|M16 17H8",
	"chart":          "M12 20V10|M18 20V4|M6 20v-4",
	"chevron-down":   "m6 9 6 6 6-6",
	"search":         "c:11,11,8|m21 21-4.3-4.3",
	"bell":           "M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9|M10.3 21a1.94 1.94 0 0 0 3.4 0",
	"user":           "M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2|c:12,7,4",
	"zap":            "M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z",
	"arrow-right":    "M5 12h14|m12 5 7 7-7 7",
	"arrow-up":       "m5 12 7-7 7 7|M12 19V5",
	"arrow-down":     "M12 5v14|m19 12-7 7-7-7",
	"plus":           "M5 12h14|M12 5v14",
	"triangle-alert": "m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3|M12 9v4|M12 17h.01",
	"info":           "c:12,12,10|M12 16v-4|M12 8h.01",
	"alert":          "c:12,12,10|M12 8v4|M12 16h.01",
	"recycle":        "M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8|M21 3v5h-5|M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16|M8 16H3v5",
	"hazard":         "M12 4 3 20h18Z|m10 12 4 4|m14 12-4 4",
	"download":       "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4|m7 10 5 5 5-5|M12 15V3",
	"upload":         "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4|m17 8-5-5-5 5|M12 3v12",
	"menu":           "M4 6h16|M4 12h16|M4 18h16",
	"list":           "M8 6h13|M8 12h13|M8 18h13|M3 6h.01|M3 12h.01|M3 18h.01",
	"log-out":        "M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4|m16 17 5-5-5-5|M21 12H9",
	"users":          "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2|c:9,7,4|M22 21v-2a4 4 0 0 0-3-3.87|M16 3.13a4 4 0 0 1 0 7.75",
}

// Icon menghasilkan SVG inline (ikon yang sama dengan versi Laravel).
func Icon(name, class string) template.HTML {
	if class == "" {
		class = "size-5"
	}
	var b strings.Builder
	b.WriteString(`<svg class="` + class + `" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">`)
	for _, p := range strings.Split(iconPaths[name], "|") {
		if strings.HasPrefix(p, "c:") {
			parts := strings.Split(p[2:], ",")
			if len(parts) == 3 {
				fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s"/>`, parts[0], parts[1], parts[2])
			}
		} else if p != "" {
			fmt.Fprintf(&b, `<path d="%s"/>`, p)
		}
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// Num memformat angka dengan titik ribuan: 24750 -> 24.750
func Num(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, c)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// Kg memformat teks angka menjadi "24.750 kg".
func Kg(s string) string {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return s
	}
	return Num(n) + " kg"
}

var bulan = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// Date mengubah 2026-12-05 menjadi 05 Des 2026.
func Date(s string) string {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return s
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), bulan[t.Month()-1], t.Year())
}

// DateTime mengubah 2026-12-05 13:07 menjadi 05 Des 2026, 13:07.
func DateTime(s string) string {
	t, err := time.Parse("2006-01-02 15:04", strings.TrimSpace(s))
	if err != nil {
		return s
	}
	return fmt.Sprintf("%02d %s %d, %02d:%02d", t.Day(), bulan[t.Month()-1], t.Year(), t.Hour(), t.Minute())
}

// Ucfirst: huruf pertama kapital.
func Ucfirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
