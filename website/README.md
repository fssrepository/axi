# Axi website

This directory contains the English concept site. The build imports Axi and C sources and recorded results from this repository. It requires no Axi compiler or model.

## Local preview

Use Node.js 24 and run these commands from `website/`.

```sh
npm ci
npm run dev
```

Run `npm run build` to check TypeScript and create the static site in `dist/`. Use `npm run preview` to serve that build locally.

## Editing the concept

Keep the [design guide](../guide/DESIGN.md), [language plan](../guide/TODO.md) and [independent research plan](../guide/TODO-RESEARCH.md) aligned with the examples shown on the site.

| Part of the site | Source |
|---|---|
| Introduction and section order | `src/main.tsx` |
| Navigation and repository links | `src/components/Navigation.tsx` |
| Language, Proof, native code, AIM, Evolve and portability | `src/architecture/components.ts` and `src/architecture/Evidence.tsx` |
| C23 port, threshold demo and language comparisons | `src/migration/` |
| Roadmap, deferred research and the array example | `src/research/` |
| Shared typography, layout and header | `src/styles/` |
| Logo and illustrated computing stack | `public/` |

The migration panel reads the [C reference](../benchmarks/runs/c/runs.c) and [Axi program](../benchmarks/runs/axi/runs.axi) at build time. The threshold control illustrates the expected result in the browser. The addition examples are hand-written. The native panel shows example command output. None of these panels invokes a compiler.

Evolve links each measurement to its benchmark. Keep the comparison data in `Evidence.tsx` aligned with those reports. The one-time search cost illustration is separate from the measurements. The roadmap links priorities 1–14 to the language plan and 15–18 to the independent research plan. The Qwen [dependency graph](../experiments/retrofit/examples/prefill/prefill.region.json) belongs to the deferred model experiments.

## Publishing

Push the source to `master`, then open [Deploy GitHub Pages](https://github.com/fssrepository/axi/actions/workflows/pages.yml) and choose **Run workflow** on **master**. Publishing is manual. A release checks the source revision, updates the generated files in `gh-pages` under `/docs`, requests a Pages build and checks the public `source.txt` against the selected commit.

The Pages setting is **Deploy from a branch**, **gh-pages**, **/docs**. Relative asset paths work on the GitHub project URL and at a domain root. If a custom domain is configured later in GitHub Pages, the release preserves the existing `docs/CNAME` and uses the site URL from the Pages API.
