# feedbrief

feedbrief reads RSS and Atom feeds, groups reports of the same story, and ranks the day's news by how many independent outlets reported it.

<p>
  <img src="docs/screenshots/today.png" width="195" alt="Today screen: the top story with a picture, confirmed by 3 outlets">
  <img src="docs/screenshots/today-by-topic.png" width="195" alt="Today screen scrolled down: headlines grouped by topic, with new stories marked and read ones dimmed">
  <img src="docs/screenshots/story.png" width="195" alt="Story screen: summary, link to the article and the other outlets that reported it">
  <img src="docs/screenshots/topics.png" width="195" alt="Topics screen: a switch for each topic and for the morning notification">
</p>

_The stories, outlets and pictures in these screenshots are made up._

One Go codebase and one app give you three ways to read it:

- **Command line:** `feedbrief` prints the digest as text, or as JSON Lines in a stable format for other tools.
- **Server:** `feedbrief serve` offers the digest as a small HTTP API and hosts the website. It runs on Render's free plan.
- **Website:** made for a phone and can be added to the Home Screen. It has topics, search, saved stories and a morning notification with the top headlines. The same Expo code is the base for native apps, which aren't released yet.

The digest uses only the Go standard library, and so do the encrypted push messages. The one Go dependency is the official Anthropic SDK, for [summaries](#summaries) that are off unless you set an API key. Everything in the screenshots works without one.

## Install

Requires Go 1.25 or later (the version in `go.mod`).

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

An example with 23 feeds in 10 topics is in [examples/config.json](examples/config.json). By default feedbrief reads `<user config dir>/feedbrief/config.json`: `~/.config/feedbrief/config.json` on Linux, `~/Library/Application Support/feedbrief/config.json` on macOS, and `%AppData%\feedbrief\config.json` on Windows.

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

## Server

`feedbrief serve` runs the same digest as a small read-only HTTP API, for the mobile app and website. It fetches the feeds at start and then every `--refresh` (default `1h`); requests read the latest result, and if every feed fails, the previous digest is kept.

```sh
export FEEDBRIEF_TOKEN="$(openssl rand -hex 32)"   # clients send this as a Bearer token
feedbrief serve --config examples/config.json --addr 127.0.0.1:8080
curl -H "Authorization: Bearer $FEEDBRIEF_TOKEN" "http://127.0.0.1:8080/v1/digest?topics=world,tech"
```

| Endpoint | Returns |
| --- | --- |
| `GET /v1/digest?topics=a,b` | `{"updated_at", "failed_feeds", "stories"}`; `topics` is optional and keeps only those categories |
| `GET /v1/stories/{id}` | one story, or 404 |
| `GET /v1/topics` | `{"topics": [{"name", "stories"}]}`, sorted by name |
| `GET /v1/brief?topics=a,b` | `{"topics": [{"name", "brief", "generated_at", "story_ids"}]}`: a few sentences per topic from its top 5 stories |
| `GET /v1/stories/{id}/detail` | `{"id", "detail", "generated_at", "reports": [{"source", "title", "summary", "url"}]}`: a longer summary of one story from all its reports |
| `GET /healthz` | `ok`, no token needed |

Stories use the same fields as the JSON output below. The token comes from the `FEEDBRIEF_TOKEN` environment variable rather than a flag, so it doesn't show up in the process list. `serve` also takes `--config`, `--since`, `--workers` and `--timeout`, as above; the default `--addr` only accepts local connections.

### Summaries

The brief and detail endpoints are written by Claude Haiku (`claude-haiku-5-5`) from the titles and feed snippets feedbrief already has; articles are never fetched. They need `ANTHROPIC_API_KEY` in the environment and answer 503 without it.

- Topic briefs are written after each refresh when they are missing or a day old, so opening the app doesn't wait on Claude. Stories that leave the digest are dropped from a brief's `story_ids`. If a new brief can't be written, the previous one is served; a topic with no brief at all gets an `error` field instead.
- A story's detail is written on first request and kept until any of its reports change.
- After each refresh, one Claude call groups stories that report the same event under different headlines, using each story's lead title and snippet. Merged stories list every report and count each trusted outlet toward `confirmed_by`. A group is ignored if it spans topics or names one source twice. If the call fails or the daily limit is reached, the digest is served unmatched. With about 75 stories, the prompt is roughly 22,000 characters.
- At most `--max-summaries` Claude calls (default 200) are made per day, counted in UTC; cached answers don't count. Past the limit, detail answers 429. If Claude fails or declines, detail answers 502 and nothing is cached. Each call has a 45-second limit.

### Morning notification

At `--morning` (default `07:00`) in `--morning-tz` (default `Asia/Jerusalem`), the server sends each device that turned the notification on in the app its top 3 headlines in that device's topics, as a Web Push message. On an iPhone this needs the website added to the Home Screen (iOS 16.4 or later). Apple, Google and Mozilla's push services are free and need no developer account. `--morning ""` turns it off.

| Endpoint | Does |
| --- | --- |
| `GET /v1/push/key` | `{"key"}`: the key the browser subscribes with |
| `PUT /v1/push/subscription` | saves the browser's push subscription plus `topics` and `app_url` |
| `DELETE /v1/push/subscription` | forgets it, by `{"endpoint"}` |
| `POST /v1/push/test` | sends the notification now: `{"sent"}` |

- Messages are encrypted and signed in Go's standard library (RFC 8291 and RFC 8292). The signing key is derived from `FEEDBRIEF_TOKEN`, so it survives restarts; changing the token means turning the notification on again.
- Subscriptions only go to known push services, at most 20 devices.
- Subscriptions are kept in memory. The app sends its subscription again every time it opens, so after a restart a device gets the notification again once the app has been opened. If the server is asleep at 07:00, that morning's notification is skipped.
- To keep a device subscribed across restarts, tap **Copy setup code** in the app's Topics screen and paste it into the `FEEDBRIEF_PUSH_DEVICES` environment variable (on Render: the service's Environment page). Separate several devices' codes with spaces. The server reads them at start and logs only how many it restored. A code holds that device's push keys, so keep it out of the repo, issues and logs; on its own it can't send anything, because sending also needs the key derived from `FEEDBRIEF_TOKEN`.

### Deploy on Render

The repo has a `Dockerfile` and a `render.yaml` Blueprint for one free Render web service in Frankfurt. In the Render dashboard, choose New > Blueprint, pick this repository, and paste your Anthropic API key when asked. Render generates `FEEDBRIEF_TOKEN`; copy it from the service's Environment page into the app. Every push to `main` redeploys. The image includes the app's web build, so the service's address opens the app in a browser; sign in there with the same address and token.

The image uses `examples/config.json` as its feed list. To change the feeds, edit that file or point the Dockerfile at another one.

What the free plan means for feedbrief:

- The service sleeps after 15 minutes without requests and takes about a minute to wake. While it sleeps, the feeds aren't refreshed, so the first request after a sleep waits for the wake-up and a fresh fetch. To keep it awake, set the service's address (for example `https://your-service.onrender.com`) as the repository variable `FEEDBRIEF_URL` under Settings > Secrets and variables > Actions > Variables. The `Keep server awake` workflow then requests `/healthz` every 10 minutes. Running all month uses about 744 of Render's 750 free hours per workspace, so this leaves no room for a second free service. GitHub can start scheduled runs late, so an occasional wake-up wait can still happen.
- Everything is kept in memory, so a sleep, restart or deploy clears the digest, the cached briefs and details, and the daily call count. Each wake makes one matching call and rewrites one brief per topic; with the example config that is 3 Haiku calls, a fraction of a cent (an estimate, not measured), and details opened again are paid again. `--max-summaries` limits calls per run, not per day across restarts, so set a monthly spend limit in the Anthropic Console as the real ceiling.

## App

`app/` holds the Expo (React Native, TypeScript) app for Android, iPhone and the web. The web version is the one in use; Android and iPhone share the same code but have no installable build yet. The app signs in with the server address and token, then offers:

- **Today:** the top story, then five headlines per topic with a See all button. Stories that are new since your last visit are marked, and ones you've read are dimmed. Pull down to refresh.
- **Story:** the feed's summary, a link to the article, and links to every other outlet that reported it. Compare on Ground News copies the article's link and opens Ground News, where you paste it.
- **Search:** finds words in today's stories.
- **Saved:** stories you keep for later, stored on the device.
- **Topics:** chooses which topics Today shows, and turns on the [morning notification](#morning-notification) (website only).

```sh
cd app
npm ci
npm test && npm run typecheck && npm run lint
npx expo start                  # open in Expo Go on a phone
npx expo export --platform web  # web build in app/dist
```

`feedbrief serve --web-dir app/dist` serves the web build at `/`, next to the API, so a phone browser can use it at the server's address. `/v1/` and `/healthz` always go to the API, and the API still needs the token.

## Sample output

A real run on 2026-12-18 at 14:50 UTC, with the five feeds the example config had then, printed 82 stories. Excerpt:

```text
Ukraine strikes Russian bridge to Crimea, Moscow-installed official says
  BBC World · world · 2026-12-18 14:44 UTC
  Train services were temporarily suspended following the strikes but the extent of the damage is unclear.
  https://www.bbc.co.uk/news/articles/cvglrr7804rro?at_medium=RSS&at_campaign=rss
  Unconfirmed: single source

...

We have never seen this many cyber-attacks. This is why they're happening
  BBC World · world · 2026-12-18 11:56 UTC
  There has been an explosion in hacking in the last two months, hitting services and big brands alike.
  https://www.bbc.co.uk/news/articles/cm879zv1v791o?at_medium=RSS&at_campaign=rss
  Also reported by: BBC Technology
  Unconfirmed: single source
```

The last line of each story says how many independent trusted outlets reported it (see [Trust and corroboration](#trust-and-corroboration)). In this run, BBC World and BBC Technology carried the same article, so it counts as one outlet.

The same story as JSON Lines (`--json`; `image_url` was added after this run):

```json
{"id":"3b2c460c2767d28d0a3838a0e2cd8b29","title":"We have never seen this many cyber-attacks. This is why they're happening","url":"https://www.bbc.co.uk/news/articles/cm879zv1v791o?at_medium=RSS&at_campaign=rss","source":"BBC World","category":"world","published_at":"2026-12-18T11:56:13Z","summary":"There has been an explosion in hacking in the last two months, hitting services and big brands alike.","also_reported_by":[{"source":"BBC Technology","url":"https://www.bbc.co.uk/news/articles/cm879zv1v791o?at_medium=RSS&at_campaign=rss"}],"confirmed_by":1}
```

## JSON output

With `--json`, feedbrief prints one object per line, in the same order as the text output. This format is a stable contract:

```json
{"id":"string","title":"string","url":"string","source":"string","category":"string or null","published_at":"RFC 3339 string or null","summary":"string","image_url":"string or null","also_reported_by":[{"source":"string","url":"string"}],"confirmed_by":0}
```

- `id` is the first 32 hex characters of the SHA-256 of the story's normalized URL, so it is the same across runs.
- `source` and `category` come from your config. `category` is `null` when the feed has none.
- `published_at` is in UTC, or `null` when the feed gives no usable date.
- `summary` is plain text, the feed's whole snippet up to 1,200 characters. It may be empty. The text output shortens it to 280.
- `image_url` is the https address of the feed's picture for the story, or `null` when it has none. Added in v0.2.
- `also_reported_by` lists the other feeds that carried the story. It is always an array.
- `confirmed_by` is the number of independent trusted outlets that reported the story, an integer of 0 or more. Added in v0.2; consumers that ignore unknown fields are unaffected.

## How deduplication works

Three checks, kept deliberately simple:

1. **Same URL.** Links are normalized before comparing: the scheme becomes https, the host is lowercased, and default ports, user info, `#fragments`, trailing slashes and tracking parameters (`utm_*`, `fbclid`, `gclid`) are removed. The remaining query parameters are sorted. Items whose normalized links match are one story.
2. **Similar title.** Each title is lowercased and split into words, and common stopwords ("the", "of", "in", ...) are removed. Two stories match when the Jaccard similarity of their word sets (shared words divided by all distinct words) is at least 0.6. Titles with fewer than three words left only match by URL, so generic titles like "Live updates" don't merge. Matching is transitive: if A matches B and B matches C, all three are one story.
3. **Similar report from another outlet.** Each report's title and summary are split into words the same way, with a longer stopword list, possessive 's and plural s removed. Each word is weighted by how rare it is among all reports in the run, and title words count twice. Two reports from different sites, published within 48 hours of each other, match when the cosine similarity of their weighted words is at least 0.35. This catches the same story under different headlines ("US and China agree to extend trade truce by six months" and "U.S. and China agree to extend their trade truce for 6 months") without an AI call. The threshold was picked on a day of real feeds to keep false matches rare, so it still misses some true ones. Closely related reports about one event, such as two angles on the same ceasefire, can end up as one story.

Within a story, the earliest dated report leads and supplies the title, link and summary. The others are listed under "Also reported by".

Known limitation: word-set similarity ignores meaning, so "Oil prices fall sharply today" and "Oil prices rise sharply today" are treated as one story.

## Trust and corroboration

Each story gets `confirmed_by`: the number of distinct sites (link hosts, ignoring a leading `www.`) that reported it through a feed whose `trust` is not `low`. Two feeds from the same outlet link to the same site, so they count once, and aggregators set to `low` never confirm a story. The text output prints "Confirmed by N independent sources" for two or more, otherwise "Unconfirmed: single source" or "Unconfirmed: no trusted source".

Stories are ranked by `confirmed_by`, highest first, then newest first, with undated stories last within each count.

This only counts reports that deduplication grouped together. Outlets often word the same story differently, and check 3 still misses some of them. `feedbrief serve` with an API key also asks Claude, after each refresh, which stories report the same event, merges them, recounts `confirmed_by` and ranks again (see [Summaries](#summaries)).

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
