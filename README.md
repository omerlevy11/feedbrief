# feedbrief

feedbrief reads RSS and Atom feeds, groups duplicate stories, and prints a short daily digest.
It is a small Go CLI with no third-party dependencies, readable terminal output, and a stable JSON Lines format for other tools.

## Install

Requires Go 1.24.7 or later (the version in `go.mod`).

```sh
go install github.com/omerlevy11/feedbrief/cmd/feedbrief@latest
```

## Usage

Create a config file listing your feeds. Each feed has a `name`, an http(s) `url` and an optional `category`:

```json
{
  "feeds": [
    {"name": "BBC World", "url": "https://feeds.bbci.co.uk/news/world/rss.xml", "category": "world"},
    {"name": "Hacker News", "url": "https://news.ycombinator.com/rss", "category": "tech"}
  ]
}
```

A five-feed example is in [examples/config.json](examples/config.json). By default feedbrief reads `<user config dir>/feedbrief/config.json`: `~/.config/feedbrief/config.json` on Linux, `~/Library/Application Support/feedbrief/config.json` on macOS, and `%AppData%\feedbrief\config.json` on Windows.

```sh
feedbrief                                   # last 24 hours, text
feedbrief --config examples/config.json     # use another config file
feedbrief --since 72h                       # widen the time window
feedbrief --json                            # JSON Lines for other tools
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `--config` | see above | path to the config file |
| `--since` | `24h` | show stories published within this duration (Go duration syntax: `12h`, `72h`) |
| `--json` | off | print JSON Lines instead of text |
| `--workers` | `8` | maximum feeds fetched at once |
| `--timeout` | `10s` | timeout for each feed, including reading the body |

Feeds that fail (network errors, timeouts, bad status, malformed XML, responses over 5 MiB) are reported on stderr and skipped. Exit codes: `0` if at least one feed succeeded, `1` if every feed failed, `2` for usage or config errors.

Stories without a date are kept and listed last, since their age is unknown.

## Sample output

SAMPLE_OUTPUT_PLACEHOLDER

## JSON output

With `--json`, feedbrief prints one object per line, newest first. This format is a stable contract:

```json
{"id":"string","title":"string","url":"string","source":"string","category":"string or null","published_at":"RFC 3339 string or null","summary":"string","also_reported_by":[{"source":"string","url":"string"}]}
```

- `id` is the first 32 hex characters of the SHA-256 of the story's normalized URL, so it is the same across runs.
- `source` and `category` come from your config. `category` is `null` when the feed has none.
- `published_at` is in UTC, or `null` when the feed gives no usable date.
- `summary` is plain text, at most 280 characters. It may be empty.
- `also_reported_by` lists the other feeds that carried the story. It is always an array.

## How deduplication works

Two passes, kept deliberately simple:

1. **Same URL.** Links are normalized before comparing: the scheme becomes https, the host is lowercased, and default ports, user info, `#fragments`, trailing slashes and tracking parameters (`utm_*`, `fbclid`, `gclid`) are removed. The remaining query parameters are sorted. Items whose normalized links match are one story.
2. **Similar title.** Each title is lowercased and split into words, and common stopwords ("the", "of", "in", ...) are removed. Two stories match when the Jaccard similarity of their word sets (shared words divided by all distinct words) is at least 0.6. Titles with fewer than three words left only match by URL, so generic titles like "Live updates" don't merge. Matching is transitive: if A matches B and B matches C, all three are one story.

Within a story, the earliest dated report leads and supplies the title, link and summary. The others are listed under "Also reported by".

Known limitation: word-set similarity ignores meaning, so "Oil prices fall sharply today" and "Oil prices rise sharply today" are treated as one story.

## Security

Feed content is untrusted. feedbrief caps each response at 5 MiB and strips HTML, terminal escape sequences, control characters and Unicode bidi overrides from every text field before printing. Only http and https links are kept.

## Development

```sh
go test -race ./...
golangci-lint run
```

Tests use local fixtures and `httptest` servers, never the live internet. CI runs both commands on every pull request.

## License

MIT. See [LICENSE](LICENSE).
