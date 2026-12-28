# smpark.in

## Misthrow

`/misthrow` is a scorecard for the dice game Qwixx: the web version of the Misthrow app
(`smparkin/misthrow`), without its history and what goes with that: the statistics and everyone's
scores. It's all in `site/templates/misthrow.html`. The card
is saved in the browser (`localStorage`), and the server only sends the page. Nothing on the
site links to it.

The rules are the same as in the app's `Card.swift`, so change both. They're tested with
`node --test site/misthrow.test.mjs`, which the image build doesn't run.

## Mandatory Fun

`/mf/` (mandatory fun) is unlisted: nothing on the site links to it and every response is
marked `noindex`, so it's only reachable by its link. Posts aren't in this repo.
The server reads them at request time from the folder named by `MF_DIR`,
which a separate posts repo deploys into. Without `MF_DIR`, `/mf/` is a 404.

Each post is a folder with an `index.md` plus any photos it uses:

```
$MF_DIR/
  2026-12-14-ski-trip/
    index.md        → /mf/2026-12-14-ski-trip/
    lift.jpg        → /mf/2026-12-14-ski-trip/lift.jpg
```

`index.md` starts with front matter (`title` is optional; without it the date
is the heading), then Markdown (GitHub-flavored; raw HTML
is dropped). Link photos by file name, e.g. `![Lift](lift.jpg)`.

```markdown
---
title: Ski trip
date: 2026-12-14
---

Went skiing...
```

The index lists posts newest first. A post with missing or malformed front
matter is left out and logged. Files starting with `.` and `.md` sources are
never served. See `site/testdata/mf/` for a full example, and preview posts
locally with:

```
MF_DIR=path/to/posts go run .
```

Photos are served as-is, so resize them before committing (around 1600px wide
is plenty).

On the NUC, `/home/smparkin/apps/website` is already mounted read-only at
`/data` (for RADS), so the posts repo deploys into
`/home/smparkin/apps/website/mf` and the homelab compose file
(`nuc/website/docker-compose.yml`) only needs:

```yaml
    environment:
      MF_DIR: /data/mf
```
