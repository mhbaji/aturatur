# AturAtur

Aplikasi manajemen proyek kanban (ala Trello) yang berjalan lokal.
Frontend HTML/CSS/JS, backend Go, database SQLite, jendela WebView.
Brief lengkap: `../BRIEF-Aplikasi-Manajemen-Proyek.md`.

**Status: versi 1.3.0 (fase 0–17 selesai).** Multi-board; list dan kartu bisa ditambah, diubah, dihapus, dan dipindah dengan drag & drop.
Klik kartu untuk membuka **detail kartu**: judul, label berwarna (per board), tenggat, deskripsi, dan checklist
dengan progres. Kartu di papan menampilkan label, tenggat (merah bila lewat), dan progres checklist.
Fase 4 menambah: **pencarian kartu** per board (judul, deskripsi, item checklist; tombol `/`), pintasan keyboard
(`/` cari, `N` tambah kartu, `?` bantuan), **tema dan board terakhir diingat** (disimpan di database, karena port
berubah tiap start), dan **cadangan harian otomatis** di `data/backups/` (7 terbaru).
Fase 5 menambah **jadwal**: tanggal mulai dan tenggat pada kartu dan item checklist, waktu selesai otomatis,
tanda **Ditunda**, dan status turunan (Belum mulai / Berjalan / Selesai / Ditunda). Aturan: tanggal mulai tidak
boleh setelah tenggat; kartu dianggap "Berjalan" bila tanggal mulainya hari ini atau lebih awal.
Fase 6 menambah menu **⋯** pada kartu (Edit, Pindah, Hapus) dan **pindah kartu lintas board**: pilih board, list,
dan posisi (paling atas/bawah). Label dicocokkan di board tujuan berdasarkan nama + warna dan dibuat bila belum ada;
checklist, tanggal, dan status ikut pindah. Tombol "Pindah" juga ada di dialog kartu.
Fase 7 menambah **lampiran** di bawah deskripsi kartu: unggah file (maks **20 MB**, juga lewat seret-lepas) dan
tambah link (hanya `http`/`https`). Berkas yang bisa dijalankan (`.exe .bat .cmd .ps1 .msi .scr .js .vbs`, termasuk
ekstensi ganda seperti `foto.jpg.exe`) ditolak. File disimpan di `data/attachments/` dengan nama acak tanpa ekstensi
dan selalu diunduh sebagai berkas (tidak pernah dibuka langsung di aplikasi). Link dibuka di peramban bawaan.
File yatim (kartu/board dihapus) dibersihkan otomatis. Cadangan harian kini juga menyalin lampiran ke
`data/backups/attachments/`; lampiran yang dihapus masih ada di cadangan 7 hari.
Fase 8 menjadikan halaman depan sebuah **dasbor**: daftar board, **ringkasan** jumlah kartu (belum mulai, berjalan,
ditunda, selesai) dan item checklist (belum mulai, berjalan, selesai) dari semua board aktif, serta daftar item
checklist yang **paling dekat deadline** (yang terlambat di atas; kartu bertenggat dilihat di timeline). Klik satu entri untuk membuka board dan kartunya.
Aplikasi kini selalu dibuka di dasbor; board yang terakhir dibuka diberi tanda kecil.
Fase 9 menambah **timeline** di dasbor (di bawah daftar board): tanggal hari ini ±10 hari terlihat sekaligus, geser ke
samping untuk tanggal lain (data dimuat bertahap saat mendekati tepi). Tiap kartu bertanggal berupa satu batang dari
tanggal mulai sampai tenggat, berwarna menurut status; kartu tanpa tenggat dan belum selesai berupa batang terbuka.
Tombol ▸ di samping kartu menampilkan item checklist-nya. Kartu tanpa tanggal dihitung di catatan "belum dijadwalkan".
Fase 10 memoles: judul kartu, list, dan board bisa dibuka dengan Enter atau Spasi; menu ⋯ dan timeline bisa dipakai
dengan papan ketik; sudah diuji dengan ±500 kartu di peramban dan 3000 kartu di database (`TestLargeDataset`).
Untuk rilis, jalankan `.\build.ps1`: ia menjalankan semua tes lalu menghasilkan `aturatur.exe` satu file.
Fase 11 (tahap 2B, lihat `../RENCANA-Pengembangan-Tahap-2B.md`): bagian Label di modal kartu tertutup sampai tulisan
"Label" diklik (label terpasang tetap terlihat di sampingnya); deskripsi kartu disimpan lewat tombol Edit/Simpan/Batal
(Ctrl+Enter menyimpan; menutup modal dengan teks belum tersimpan meminta konfirmasi); daftar "paling dekat deadline"
hanya berisi item checklist.
Fase 12: tiap item checklist bisa punya **deskripsi panjang** (maks. 5000 karakter, teks biasa) selain judul singkatnya.
Tombol 📝 di baris item membuka editor Edit/Simpan/Batal yang sama dengan deskripsi kartu; item yang punya deskripsi
menampilkan satu baris pratinjau. Ada migrasi baru `0004_item_description.sql` (otomatis dijalankan saat aplikasi dibuka;
data lama aman, deskripsi awalnya kosong).
Fase 13: item dan checklist bisa **diduplikat**. Tombol ⋯ di baris item membuka menu (Duplikat, Pindah ke…); tombol ⧉ di
kepala checklist menyalin seluruh checklist beserta itemnya ("{judul} (salinan)"). Salinan tidak membawa tanggal dan
tidak berstatus selesai, jadi pekerjaan yang sama tidak terhitung dua kali di dasbor.
Fase 14: **item bisa dipindah antar checklist** dalam satu kartu: seret pegangan ⋮⋮ di kiri baris, atau pakai menu ⋯ →
"Pindah ke: {checklist}". Teks, deskripsi, tanggal, dan status selesai ikut terbawa.
Fase 15 merilis **versi 1.1.0** setelah regresi penuh dan uji kartu besar (600 item dalam 6 checklist terbuka <1 detik).
Fase 16: tiap item checklist bisa punya **beberapa link**: alamat web (`http`/`https`) atau **path file/folder lokal**
(`C:\Dokumen\laporan.xlsx`, `\\server\folder`, atau `file:///...`; tanda kutip dari "Copy as path" otomatis dibuang).
Tombol 🔗 di baris item membuka isian tempel (Enter menambah, bisa berkali-kali; Esc menutup); link tampil sebagai chip di
bawah teks item dan satu klik membukanya (web di peramban bawaan, file/folder di aplikasi bawaan Windows). Yang dibuka
selalu alamat yang tersimpan di database, bukan kiriman dari halaman. File yang bisa menjalankan program (`.exe .bat .cmd
.ps1 .msi .scr .js .vbs .lnk .hta .reg .jar .com .dll ...`, termasuk ekstensi ganda) ditolak. Maks. 20 link per item;
duplikat item/checklist ikut menyalin link-nya. Path relatif tidak diterima (browser tidak memberi path asli file, jadi
tempel path dari Explorer: Shift+klik kanan → "Copy as path"). Ada migrasi `0005_item_links.sql`.
Versi 1.2.1: di timeline dasbor, kartu atau item yang punya tanggal mulai **atau** tenggat (salah satu saja, juga yang mulainya masih di depan) selalu tampil biru, tidak lagi abu-abu; status aslinya tetap ada di tooltip.
Fase 17: **log kegiatan**. Tombol "Log" di header board menampilkan apa saja yang terjadi di board itu (board, daftar,
kartu, label, checklist, item, link, lampiran; kartu yang pindah dari/ke board lain muncul di kedua board). Di dalam kartu, bagian
"Log kegiatan ▸" paling bawah menampilkan riwayat kartu itu saja. Keduanya tersembunyi secara default dan dimuat ulang tiap
dibuka; terbaru di atas, 50 baris per halaman ("Muat lebih banyak"). Log ditulis oleh *trigger* SQLite (migrasi `0006_activity_log.sql`),
jadi semua jalur perubahan tercatat tanpa mengubah tiap fungsi. Yang dicatat hanya kejadian, bukan isi (deskripsi cukup
"diubah"). Urutan kartu/item di dalam satu daftar tidak dicatat. Menghapus kartu/daftar mencatat satu baris, bukan satu per isi;
menghapus board ikut menghapus lognya. Menyalin checklist dicatat satu baris.
Pakai aplikasi ±1 minggu untuk proyek nyata, lalu catat keluhan. Sisa ide ada di BRIEF bagian 5 (tahap 2 dan 3).

## Prasyarat (Windows)
- Go 1.22+ (https://go.dev/dl)
- Microsoft Edge WebView2 Runtime (sudah ada di Windows 10/11 terbaru)

## Langkah pertama
```powershell
cd "C:\Manage Proyek\aturatur"
.\build.ps1          # tidy deps, embed ikon, tes, build aturatur.exe
.\aturatur.exe       # buka jendela AturAtur
```
Kalau PowerShell menolak menjalankan `build.ps1` (kebijakan eksekusi skrip), pakai cara ini:
```powershell
cd "C:\Manage Proyek\aturatur"
powershell -ExecutionPolicy Bypass -File .\build.ps1
```
`go mod tidy` perlu internet sekali untuk mengunduh `modernc.org/sqlite`,
`github.com/jchv/go-webview2`, dan `golang.org/x/sys`.

## Mode pengembangan (browser, tanpa jendela)
```powershell
go run ./cmd/server -port 8080     # lalu buka http://127.0.0.1:8080
```
Berkas frontend di-embed saat kompilasi: setelah mengubah `web/`, jalankan ulang perintah di atas.

## Struktur
```
cmd/app/        program desktop (server + WebView)
cmd/server/     mode headless untuk pengembangan
internal/app/       merangkai DB + handler + server
internal/db/        buka SQLite, migrasi
internal/handler/   HTTP handler (api.go = endpoint board/list/kartu)
internal/store/     semua SQL: board, list, kartu, pemindahan (move.go), label/checklist/detail (detail.go)
internal/position/  urutan REAL (fractional indexing)
internal/paths/     lokasi folder data (di sebelah .exe)
internal/shell/     jendela WebView (Windows)
migrations/     0001_init.sql, ...
web/            index.html, css/, js/ (+ js/lang/id.js kamus bahasa)
winres/         ikon dan manifest untuk .exe
assets/         aturatur-icon.svg / .png / .ico
data/           dibuat otomatis di sebelah .exe (app.db, attachments/)
```

## Aturan
- Teks tampilan hanya lewat `web/js/lang/id.js`; kode, komentar, tabel, API, dan commit berbahasa Inggris.
- API mengirim galat sebagai kode (`{"error":{"code":"..."}}`), bukan kalimat.
