# Rangka Project Rules & Guidelines

Monorepo: **Vite + React + TypeScript** (`apps/web`) & **Go + PostgreSQL + Redis** (`apps/api`).

---

## 1. Commit Approval Protocol
- Never run `git commit`, `git push`, or open a pull request unless explicitly requested in that turn.
- An approved task is **not** approval to commit (e.g. "fix bugs 1 to 3" authorizes the fix, not the commit).
- Do the work, verify it, leave changes in the working tree or staged, and report back with the diff. Commit only when instructed.

---

## 2. Git Commit Conventions
Format:
```text
[VERSION] | [DATE] | [MAIN_TITLE]
1. [FEATURE]: [DETAIL_OF_THE_WORK]
```
- **[VERSION]**: Read from root `.env` / `apps/web/package.json` (or current release tag), formatted as `v[VERSION]` (e.g. `v0.1.0`).
- **[DATE]**: Execution date formatted as `DD Mmm YYYY` (e.g. `08 Dec 2026`).
- **[MAIN_TITLE]**: Concise high-level summary of the change.
- **[FEATURE]**: Specific module, package, or scope name (e.g. `web-editor`, `api-tasks`, `contracts`).
- **[DETAIL_OF_THE_WORK]**: Clear explanation of changes and integration caveats. If multiple distinct tasks share the same `[FEATURE]`, create separate numbered lines repeating the feature name.

---

## 3. Monorepo & Module Organization
```text
apps/web/src/
  features/<FeatureName>/
    <FeatureName>.types.ts     # Module-scoped TypeScript types & interfaces
    <FeatureName>.hooks.ts     # Custom hooks (or .hooks.tsx)
    components/                # Feature-specific child components (Modals, Cards, Lists)
  components/                  # Reusable global UI components (shadcn/ui & shared primitives)
  types/                       # Global TypeScript type definitions
  lib/                         # API client, utilities, markdown converter, ws client

apps/api/
  cmd/server/                  # Application entrypoint
  internal/<domain>/           # Domain-scoped handlers, services, repositories
  migrations/                  # SQL migrations

packages/contracts/            # OpenAPI spec & generated TypeScript types
```

---

## 4. Type Management & Scoping Rules (`apps/web`)
1. **Module-Scoped Types (`<FeatureName>.types.ts`)**:
   - Hanya menyimpan types/interfaces yang digunakan secara eksklusif di dalam modul/fitur tersebut.
2. **Global Types (`apps/web/src/types/`)**:
   - Jika suatu type digunakan di lebih dari satu modul/fitur (bersifat reusable/global), pindahkan type tersebut ke `apps/web/src/types/`.
   - Type yang berasal dari kontrak API tetap mengikuti generated types di `packages/contracts/`.
3. **Pengecualian Component Props**:
   - Type yang berkaitan dengan props komponen (misal: `Props`, `ModalProps`) **harus tetap disimpan di modul/komponen tempat ia dibuat (modul pertama)**.
   - Modul lain yang memerlukan type props tersebut harus mengimpornya langsung dari komponen/modul asal (`export type ...`).

---

## 5. Code Quality & ESLint Rules
- **Kepatuhan Penuh terhadap ESLint & TypeScript**: Seluruh kode harus mematuhi aturan ESLint dan `tsc` yang berlaku pada project.
- **Aturan Pengabaian (Ignore Comments)**: Dilarang menggunakan komentar pengabaian/ignore (seperti `// eslint-disable...`, `/* eslint-disable */`, `@ts-ignore`, `@ts-nocheck`, dsb.) di file mana pun, kecuali diminta secara eksplisit oleh user. Selesaikan masalah kode sesuai standar TypeScript/ESLint yang benar.

---

## 6. Language & UI Conventions
- Seluruh teks yang tampil ke pengguna (*UI labels, validation messages, toasts, placeholder text*) menggunakan **Bahasa Indonesia**.

---

## 7. Plan Conventions & Revision History Protocol
- **Storage Location**: Save all plans inside `.dump/plans/`.
- **Technical & Audit MD Location**: Save all technical documentation, audit reports, and migration MD files inside `.dump/docs/md/[file-name].md` instead of the repository root.
- **Filename Pattern**: `[Plan-seq]. [Nama Plan] [Revisi].md` (e.g. `1. Doc-to-Task Traceability Rev.0.md`).
- **Revision Handling**: Never overwrite existing plan revisions. When updating, increment the revision number (`Rev.0` -> `Rev.1` -> `Rev.2`) so an immutable audit trail is preserved.
- **Strict Read Rule on `.dump`**: Never read any files inside `.dump/` unless explicitly requested by the user in that turn.
