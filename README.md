# feedbrief

feedbrief reads RSS and Atom feeds, groups duplicate stories, and prints a short daily digest.
It is a small Go CLI with no third-party dependencies, readable terminal output, and a stable JSON Lines format for other tools.

## Install

Requires Go 1.24.7 or later (the version in `go.mod`).

```sh
go install github.com/omerlevy11/feedbrief/cmd/feedbrief@latest
```

## Usage

Create a config file listing your feeds. Each feed has a `name`, an http(s) `url`, an optional `category` and an optional `trust` level (`high`, `standard` or `low`; default `standard`). `blocked_domains` lists sites you never want to see: stories linking to them or their subdomains are dropped, even when they arrive through another feed. `exclude_path_segments` drops stories whose URL path contains one of these whole segments (case-insensitive), which keeps out opinion sections such as the Guardian's `/commentisfree/`.

```json
{
  "feeds": [
    {"name": "BBC World", "url": "https://feeds.bbci.co.uk/news/world/rss.xml", "category": "world", "trust": "high"},
    {"name": "Hacker News", "url": "https://news.ycombinator.com/rss", "category": "tech", "trust": "low"}
  ],
  "blocked_domains": ["example-untrusted.com"],
  "exclude_path_segments": ["opinion", "commentisfree"]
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

A real run against five news feeds on 2026-12-18 at 14:16 UTC printed 103 stories. Excerpt:

```text
Ukraine strikes Russian bridge to Crimea, Moscow-installed official says
  BBC World · world · 2026-12-18 14:08 UTC
  Train services were temporarily suspended following the strikes but the extent of the damage is unclear.
  https://www.bbc.co.uk/news/articles/cvglrr7804rro?at_medium=RSS&at_campaign=rss

German states back commission to assess possible AfD ban
  BBC World · world · 2026-12-18 14:01 UTC
  Twelve of Germany's 16 states have backed the move to examine whether a ban on the AfD would be possible under the constitution.
  https://www.bbc.co.uk/news/articles/cm7022219kl4o?at_medium=RSS&at_campaign=rss

Using Apple's foundation models in Wolfram Language sessions
  Hacker News · tech · 2026-12-18 13:52 UTC
  Comments
  https://community.wolfram.com/t/using-apples-foundation-models-in-wolfram-language-sessions/28659

...

Trump says he has 'nothing to hide' after Congress overrides Epstein files veto
  BBC World · world · 2026-12-18 10:44 UTC
  The rare rebuke of Trump came hours after he vetoed the bill, arguing it put victims' privacy at risk and opened officials to legal "attack".
  https://www.bbc.co.uk/news/articles/cqj9mmre7v1mo?at_medium=RSS&at_campaign=rss
  Also reported by: The Guardian World
```

The same story as JSON Lines (`--json`):

```json
{"id":"6d86664f37c791274be94fff13b7b40b","title":"Trump says he has 'nothing to hide' after Congress overrides Epstein files veto","url":"https://www.bbc.co.uk/news/articles/cqj9mmre7v1mo?at_medium=RSS&at_campaign=rss","source":"BBC World","category":"world","published_at":"2026-12-18T10:44:25Z","summary":"The rare rebuke of Trump came hours after he vetoed the bill, arguing it put victims' privacy at risk and opened officials to legal \"attack\".","also_reported_by":[{"source":"The Guardian World","url":"https://www.theguardian.com/us-news/live/2026/dec/18/donald-trump-corey-booker-jeffrey-epstein-files-doj-congress-latest-news-updates"}]}
```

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
