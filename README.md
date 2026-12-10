# Rangka

Platform terpadu **Task Management** dan **Engineering Documentation** (PRD, Code Convention, RFC, ADR, Runbook) dengan keterlacakan dua arah (*Doc-to-Task Traceability*), editor blok kompatibel Markdown, analitik Sprint & Story Point, serta integrasi Git dan Woodpecker CI.

---

## Fitur Utama

- **Doc-to-Task Traceability**: Mengubah blok requirement di PRD langsung menjadi Task (`task_doc_links`) dengan deteksi perubahan konten (*out-of-sync*) dan penanganan blok terhapus (*orphaned block*).
- **Markdown-Compatible Block Editor**: Editor berbasis Tiptap dengan `@tiptap/extension-unique-id`, tabel, *syntax highlighting*, diagram Mermaid, ekspor `.md`, dan impor ulang `.md` menggunakan *two-pass block matching*.
- **Task Management & Sprint Analytics**: Papan Kanban (`@dnd-kit`), tampilan daftar, skala Story Point (*Fibonacci*, *T-Shirt* `XS=1..XL=8`, *Linear*), *roll-up* poin per kolom & parent, Sprint Velocity, serta *daily burndown snapshots*.
- **Integrasi Git & Woodpecker CI**: Adapter untuk GitHub & GitLab (verifikasi webhook, *idempotency* Redis, auto-transisi status via regex kode task `\b([A-Z][A-Z0-9]+-\d+)\b`) serta Woodpecker CI (*pipeline runs*, *view step logs*, *re-run*).
- **Real-time, Search & Keamanan**: WebSocket Hub + Redis Pub/Sub untuk notifikasi dan pembaruan langsung, Global Quick Search (`Ctrl+K` / `Cmd+K`) berbasis PostgreSQL `tsvector`, autentikasi sesi `HttpOnly` + CSRF `X-Requested-With`, Personal Access Token (`rgk_live_*`), dan enkripsi kredensial AES-256-GCM.
- **Mode Siang / Mode Malam**: Toggle tema terang & gelap dengan persistensi `localStorage`.

---

## Struktur Monorepo

```text
.
├── apps/
│   ├── api/                 # Backend Go (cmd/server, internal/*, migrations/)
│   └── web/                 # Frontend SPA (Vite + React 19 + TypeScript + Tailwind CSS v4)
├── packages/
│   └── contracts/           # Spesifikasi OpenAPI 3.1 & generated types (Go & TypeScript)
├── deploy/
│   ├── Dockerfile           # Multi-stage build -> gcr.io/distroless/static-debian12:nonroot
│   └── docker-compose.yml   # PostgreSQL 16 & Redis 7
├── .env.example
└── Makefile
```

---

## Prasyarat

- **Go** `1.23+`
- **Node.js** & **pnpm**
- **Docker** & **Docker Compose** (untuk PostgreSQL 16 & Redis 7)
- **golang-migrate** (`migrate` CLI)

---

## Memulai Pengembangan Lokal

1. **Salin konfigurasi environment**:
   ```bash
   cp .env.example .env
   ```
   Sesuaikan `DATABASE_URL`, `REDIS_URL`, `S3_URL`, dan `APP_ENCRYPTION_KEY` (64 karakter hex / 32 byte) bila diperlukan.
   Format `S3_URL`:
   ```text
   s3://<AWS_ACCESS_KEY_ID>:<AWS_SECRET_ACCESS_KEY>@<HOST>/<S3_BUCKET_NAME>?region=<S3_REGION>&ssl=<true|false>
   ```

2. **Jalankan PostgreSQL & Redis**:
   ```bash
   make up
   ```

3. **Jalankan migrasi & seed data awal**:
   ```bash
   make migrate
   make seed
   ```
   Akun bawaan hasil `make seed`: `admin@rangka.dev` / `rangka12345` (Workspace `rangka-eng`, Proyek `RGK`).

4. **Instal dependensi frontend** (jika belum):
   ```bash
   cd apps/web && pnpm install
   ```

5. **Jalankan Backend & Frontend** (di dua terminal terpisah):
   ```bash
   make dev-api
   make dev-web
   ```
   Frontend berjalan di `http://localhost:5173` dan API di `http://localhost:8080`.

---

## Daftar Target `Makefile`

| Perintah | Deskripsi |
| --- | --- |
| `make up` / `make down` | Menjalankan / menghentikan PostgreSQL & Redis via Docker Compose |
| `make migrate` / `make migrate-down` | Menjalankan migrasi naik / rollback 1 versi |
| `make seed` | Mengisi data awal (user, workspace, proyek, status default) |
| `make gen-api` | Menghasilkan tipe Go (`oapi-codegen`) & TypeScript (`openapi-typescript`) dari `packages/contracts/openapi.yaml` |
| `make dev-api` / `make dev-web` | Menjalankan server API Go / dev server Vite |
| `make test` | Menjalankan seluruh test backend (`go test`) dan frontend (`vitest`) |
| `make build` | Membuild bundle frontend dan binary statis Go ke `bin/server` |

---

## Build Container Produksi

```bash
docker build -f deploy/Dockerfile -t rangka:latest .
```

Image produksi menggunakan `gcr.io/distroless/static-debian12:nonroot` dengan static binary Go yang menyertakan `apps/web/dist` via `go:embed` dan `HEALTHCHECK CMD ["/server", "healthcheck"]`.

---

## CI/CD Deployment (GitHub Actions)

Workflow [.github/workflows/deploy.yml](.github/workflows/deploy.yml) berjalan otomatis setiap kali tag `v*` di-push (contoh: `git tag v0.1.0 && git push origin v0.1.0`):

1. **CI**: Menjalankan `go vet` & `go test` di `apps/api`, serta `pnpm lint`, `tsc -b --noEmit`, dan `pnpm test` di `apps/web`.
2. **Build & SCP**: Mem-build Docker image (`deploy/Dockerfile`), menyimpan sebagai `rangka-image.tar.gz`, lalu mengirimkannya ke `/tmp` di server via SCP.
3. **Deploy**: Menjalankan `docker load` di server lalu `docker compose up -d` pada direktori `DEPLOY_PATH` (tanpa auto-migrate DB).

### GitHub Repository Secrets

| Secret | Wajib | Deskripsi |
| --- | --- | --- |
| `SSH_HOST` | Ya | IP atau hostname server tujuan |
| `SSH_USER` | Ya | Username SSH di server |
| `SSH_KEY` | Ya | Private SSH key untuk autentikasi ke server |
| `SSH_PORT` | Tidak | Port SSH (default `22`) |
| `DEPLOY_PATH` | Ya | Path direktori `docker-compose.yml` di server (contoh: `/opt/rangka`) |
