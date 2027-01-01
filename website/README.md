# Axi website

This directory contains the English concept site. Its Node dependencies and release process are independent of any future compiler, runtime or hardware project.

## Local preview

Use Node.js 24 and run these commands from `website/`.

```sh
npm ci
npm run dev
```

Run `npm run build` to check TypeScript and create the static site in `dist/`. Use `npm run preview` to serve that build locally.

## Editing the concept

Keep the [design guide](../guide/DESIGN.md) and [research plan](../guide/TODO.md) aligned with the examples shown on the site.

| Part of the site | Source |
|---|---|
| Introduction and section order | `src/main.tsx` |
| Navigation and repository links | `src/components/Navigation.tsx` |
| Six components and their examples | `src/architecture/components.ts` |
| Language examples and swap controls | `src/migration/` |
| Research questions and the array example | `src/research/` |
| Shared typography, layout and header | `src/styles/` |
| Logo and illustrated computing stack | `public/` |

The examples run locally in the browser. The migration panel displays hand-written code. It does not call a compiler.

## Publishing

Push the source to `master`, then open [Deploy GitHub Pages](https://github.com/fssrepository/axi/actions/workflows/pages.yml) and choose **Run workflow** on **master**. Publishing is manual. A release checks the source revision, updates the generated files in `gh-pages` under `/docs`, requests a Pages build and checks the public `source.txt` against the selected commit.

The Pages setting is **Deploy from a branch**, **gh-pages**, **/docs**. Relative asset paths work on the GitHub project URL and at a domain root. If a custom domain is configured later in GitHub Pages, the release preserves the existing `docs/CNAME` and uses the site URL from the Pages API.
