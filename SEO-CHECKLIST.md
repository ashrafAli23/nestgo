# NestGo Search-Visibility Checklist

The documentation site in [`docs/`](docs/) is ready to publish. Search engines can't
rank what they can't find — most of the remaining steps are one-time settings only a
repo admin can flip. Work through this list top to bottom.

## 1. Publish the docs site (biggest win)

1. GitHub → `nestgo` repo → **Settings → Pages**
2. Source: **Deploy from a branch** → Branch: `main` → Folder: `/docs` → Save
3. Wait for the build, then verify <https://ashrafali23.github.io/nestgo/> loads
   and <https://ashrafali23.github.io/nestgo/sitemap.xml> exists.

The site already ships `jekyll-seo-tag` (meta descriptions, Open Graph, JSON-LD),
`jekyll-sitemap`, `robots.txt`, and keyword-focused pages (including
[NestGo vs NestJS](docs/nestgo-vs-nestjs.md) and an [FAQ](docs/faq.md) targeting
long-tail queries).

## 2. Repo metadata (indexed directly by Google)

Run once with the GitHub CLI (or set in the repo's **About** panel):

```bash
gh repo edit ashrafAli23/nestgo \
  --description "NestJS-style web framework for Go (Golang) — dependency injection, guards, interceptors, pipes, and swappable Gin/Fiber adapters" \
  --homepage "https://ashrafali23.github.io/nestgo/" \
  --add-topic go --add-topic golang --add-topic web-framework --add-topic nestjs \
  --add-topic dependency-injection --add-topic gin --add-topic fiber \
  --add-topic rest-api --add-topic microservices --add-topic middleware \
  --add-topic http-framework --add-topic backend

gh repo edit ashrafAli23/nestgo-gin-adapter \
  --description "Gin adapter for NestGo — run the NestJS-style Go framework on Gin" \
  --homepage "https://ashrafali23.github.io/nestgo/adapters.html" \
  --add-topic go --add-topic golang --add-topic gin --add-topic nestjs --add-topic web-framework

gh repo edit ashrafAli23/nestgo-fiber-adapter \
  --description "Fiber v3 adapter for NestGo — run the NestJS-style Go framework on Fiber" \
  --homepage "https://ashrafali23.github.io/nestgo/adapters.html" \
  --add-topic go --add-topic golang --add-topic fiber --add-topic nestjs --add-topic web-framework
```

Also upload a **social preview image** (Settings → General → Social preview,
1280×640 PNG) — it controls how links render on X/LinkedIn/Slack and feeds
Google's image results.

## 3. Google Search Console

1. Add a property for `https://ashrafali23.github.io/nestgo/` (URL-prefix type).
2. Verify via the HTML-tag method: put the tag in `docs/_includes/head_custom.html`
   (just-the-docs injects it automatically).
3. Submit `sitemap.xml`. Request indexing for `/`, `/nestgo-vs-nestjs.html`, `/faq.html`.
4. Repeat for Bing Webmaster Tools (imports from GSC in one click).

## 4. pkg.go.dev (how Go developers actually search)

- Tag releases with semver (`git tag v1.4.0 && git push --tags`) — pkg.go.dev
  indexes tagged versions and ranks maintained modules higher.
- Visit `https://pkg.go.dev/github.com/ashrafAli23/nestgo` after each tag to
  trigger a re-crawl.
- The package synopses (first sentence of each `doc.go`) now include the
  "NestJS-inspired web framework for Go" phrasing that pkg.go.dev search matches.

## 5. Backlinks (what actually moves rankings)

Domain-authority links matter more than any on-page tweak:

- [ ] Submit a PR to [awesome-go](https://github.com/avelino/awesome-go) (Web Frameworks section)
- [ ] Post a "Show" thread on r/golang and Hacker News when you tag the next release
- [ ] Write one tutorial on dev.to / Medium titled around a real query
      ("Building a NestJS-style REST API in Go") linking to the docs site
- [ ] Submit to [Golang Weekly](https://golangweekly.com) and LibHunt
- [ ] Answer relevant Stack Overflow questions ("NestJS equivalent in Go") with honest,
      linked answers

## 6. Keep it fresh

Search engines reward activity: keep CHANGELOGs updated, tag releases regularly,
and add a docs page whenever a feature ships (the sitemap picks it up automatically).
