# Third-party licenses

Zee-Mirror itself is MIT licensed (see LICENSE). It uses the software below, which keeps its own license.

## Programs in the Docker image

The image starts from Alpine Linux and installs these as separate programs. Some are under the GPL. Their source is
at the links. The exact version and patches that Alpine built are at https://gitlab.alpinelinux.org/alpine/aports, in
the branch of the Alpine version named in the Dockerfile.

| Program | License | Source |
|---------|---------|--------|
| aria2 | GPL-2.0-or-later | https://github.com/aria2/aria2 |
| ffmpeg | GPL-2.0-or-later AND LGPL-2.1-or-later | https://ffmpeg.org/download.html |
| 7zip | LGPL-2.0-only | https://www.7-zip.org/download.html |
| python3 | PSF-2.0 | https://www.python.org/downloads/source/ |
| nodejs | MIT | https://github.com/nodejs/node |
| curl | curl | https://curl.se/download.html |
| rclone | MIT | https://github.com/rclone/rclone |
| yt-dlp, yt-dlp-ejs | Unlicense (yt-dlp-ejs also MIT and ISC) | https://github.com/yt-dlp |
| speedtest-cli | Apache-2.0 | https://github.com/sivel/speedtest-cli |
| mutagen | GPL-2.0-or-later | https://github.com/quodlibet/mutagen |
| websockets | BSD-3-Clause | https://github.com/python-websockets/websockets |
| requests | Apache-2.0 | https://github.com/psf/requests |
| urllib3 | MIT | https://github.com/urllib3/urllib3 |
| brotli | MIT | https://github.com/google/brotli |
| certifi | MPL-2.0 | https://github.com/certifi/python-certifi |

Every other package in the image is part of Alpine. `apk info --license <package>` shows its license.

## Go modules in the binary

The links show the full license text with the copyright notices.

| Module | Version | License |
|--------|---------|---------|
| [github.com/PuerkitoBio/goquery](https://pkg.go.dev/github.com/PuerkitoBio/goquery?tab=licenses) | v1.13.0 | BSD-3-Clause |
| [github.com/andybalholm/brotli](https://pkg.go.dev/github.com/andybalholm/brotli?tab=licenses) | v1.2.7 | MIT |
| [github.com/andybalholm/cascadia](https://pkg.go.dev/github.com/andybalholm/cascadia?tab=licenses) | v1.3.4 | BSD-2-Clause |
| [github.com/beorn7/perks](https://pkg.go.dev/github.com/beorn7/perks?tab=licenses) | v1.0.1 | MIT |
| [github.com/cenkalti/backoff/v4](https://pkg.go.dev/github.com/cenkalti/backoff/v4?tab=licenses) | v4.3.0 | MIT |
| [github.com/cespare/xxhash/v2](https://pkg.go.dev/github.com/cespare/xxhash/v2?tab=licenses) | v2.3.0 | MIT |
| [github.com/coder/websocket](https://pkg.go.dev/github.com/coder/websocket?tab=licenses) | v1.8.15 | ISC |
| [github.com/dustin/go-humanize](https://pkg.go.dev/github.com/dustin/go-humanize?tab=licenses) | v1.0.1 | MIT |
| [github.com/getsentry/sentry-go](https://pkg.go.dev/github.com/getsentry/sentry-go?tab=licenses) | v0.49.0 | MIT |
| [github.com/go-faster/errors](https://pkg.go.dev/github.com/go-faster/errors?tab=licenses) | v0.8.0 | BSD-3-Clause |
| [github.com/go-faster/jx](https://pkg.go.dev/github.com/go-faster/jx?tab=licenses) | v1.2.0 | MIT |
| [github.com/go-faster/xor](https://pkg.go.dev/github.com/go-faster/xor?tab=licenses) | v1.0.0 | BSD-3-Clause |
| [github.com/OvyFlash/telegram-bot-api/v5](https://pkg.go.dev/github.com/OvyFlash/telegram-bot-api/v5?tab=licenses) | v5.0.0-20241013102643-36756d99d4ae | MIT |
| [github.com/golang-jwt/jwt/v5](https://pkg.go.dev/github.com/golang-jwt/jwt/v5?tab=licenses) | v5.3.1 | MIT |
| [github.com/golang-migrate/migrate/v4](https://pkg.go.dev/github.com/golang-migrate/migrate/v4?tab=licenses) | v4.20.1 | MIT |
| [github.com/golang/freetype](https://pkg.go.dev/github.com/golang/freetype?tab=licenses) | v0.0.0-20170609003504-e2365dfdc4a0 | FTL or GPL-2.0-or-later |
| [github.com/google/uuid](https://pkg.go.dev/github.com/google/uuid?tab=licenses) | v1.6.0 | BSD-3-Clause |
| [github.com/gorilla/websocket](https://pkg.go.dev/github.com/gorilla/websocket?tab=licenses) | v1.5.3 | BSD-2-Clause |
| [github.com/gotd/ige](https://pkg.go.dev/github.com/gotd/ige?tab=licenses) | v0.3.0 | MIT |
| [github.com/gotd/log](https://pkg.go.dev/github.com/gotd/log?tab=licenses) | v0.1.0 | Apache-2.0 |
| [github.com/gotd/neo](https://pkg.go.dev/github.com/gotd/neo?tab=licenses) | v0.1.5 | BSD-3-Clause |
| [github.com/gotd/td](https://pkg.go.dev/github.com/gotd/td?tab=licenses) | v0.162.0 | MIT |
| [github.com/jackc/pgpassfile](https://pkg.go.dev/github.com/jackc/pgpassfile?tab=licenses) | v1.0.0 | MIT |
| [github.com/jackc/pgservicefile](https://pkg.go.dev/github.com/jackc/pgservicefile?tab=licenses) | v0.0.0-20240606120523-5a60cdf6a761 | MIT |
| [github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5?tab=licenses) | v5.11.0 | MIT |
| [github.com/jackc/puddle/v2](https://pkg.go.dev/github.com/jackc/puddle/v2?tab=licenses) | v2.2.2 | MIT |
| [github.com/joho/godotenv](https://pkg.go.dev/github.com/joho/godotenv?tab=licenses) | v1.5.1 | MIT |
| [github.com/klauspost/compress](https://pkg.go.dev/github.com/klauspost/compress?tab=licenses) | v1.20.2 | Apache-2.0 |
| [github.com/lib/pq](https://pkg.go.dev/github.com/lib/pq?tab=licenses) | v1.10.9 | MIT |
| [github.com/munnerz/goautoneg](https://pkg.go.dev/github.com/munnerz/goautoneg?tab=licenses) | v0.0.0-20191010083416-a7dc8b61c822 | BSD-3-Clause |
| [github.com/prometheus/client_golang](https://pkg.go.dev/github.com/prometheus/client_golang?tab=licenses) | v1.24.1 | Apache-2.0 |
| [github.com/prometheus/client_model](https://pkg.go.dev/github.com/prometheus/client_model?tab=licenses) | v0.6.2 | Apache-2.0 |
| [github.com/prometheus/common](https://pkg.go.dev/github.com/prometheus/common?tab=licenses) | v0.70.1 | Apache-2.0 |
| [github.com/prometheus/procfs](https://pkg.go.dev/github.com/prometheus/procfs?tab=licenses) | v0.21.1 | Apache-2.0 |
| [github.com/refraction-networking/utls](https://pkg.go.dev/github.com/refraction-networking/utls?tab=licenses) | v1.8.2 | BSD-3-Clause |
| [github.com/remyoudompheng/bigfft](https://pkg.go.dev/github.com/remyoudompheng/bigfft?tab=licenses) | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause |
| [github.com/segmentio/asm](https://pkg.go.dev/github.com/segmentio/asm?tab=licenses) | v1.2.1 | MIT |
| [github.com/shirou/gopsutil/v3](https://pkg.go.dev/github.com/shirou/gopsutil/v3?tab=licenses) | v3.24.5 | BSD-3-Clause |
| [github.com/tklauser/go-sysconf](https://pkg.go.dev/github.com/tklauser/go-sysconf?tab=licenses) | v0.3.12 | BSD-3-Clause |
| [github.com/tklauser/numcpus](https://pkg.go.dev/github.com/tklauser/numcpus?tab=licenses) | v0.6.1 | Apache-2.0 |
| [github.com/wcharczuk/go-chart/v2](https://pkg.go.dev/github.com/wcharczuk/go-chart/v2?tab=licenses) | v2.1.2 | MIT |
| [go.opentelemetry.io/otel](https://pkg.go.dev/go.opentelemetry.io/otel?tab=licenses) | v1.44.0 | Apache-2.0 |
| [go.opentelemetry.io/otel/trace](https://pkg.go.dev/go.opentelemetry.io/otel/trace?tab=licenses) | v1.44.0 | Apache-2.0 |
| [go.uber.org/atomic](https://pkg.go.dev/go.uber.org/atomic?tab=licenses) | v1.11.0 | MIT |
| [go.uber.org/multierr](https://pkg.go.dev/go.uber.org/multierr?tab=licenses) | v1.11.0 | MIT |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto?tab=licenses) | v0.60.0 | BSD-3-Clause |
| [golang.org/x/image](https://pkg.go.dev/golang.org/x/image?tab=licenses) | v0.18.0 | BSD-3-Clause |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net?tab=licenses) | v0.64.0 | BSD-3-Clause |
| [golang.org/x/sync](https://pkg.go.dev/golang.org/x/sync?tab=licenses) | v0.25.0 | BSD-3-Clause |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys?tab=licenses) | v0.50.0 | BSD-3-Clause |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term?tab=licenses) | v0.48.0 | BSD-3-Clause |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text?tab=licenses) | v0.44.0 | BSD-3-Clause |
| [golang.org/x/time](https://pkg.go.dev/golang.org/x/time?tab=licenses) | v0.16.0 | BSD-3-Clause |
| [google.golang.org/protobuf](https://pkg.go.dev/google.golang.org/protobuf?tab=licenses) | v1.36.11 | BSD-3-Clause |
| [gopkg.in/natefinch/lumberjack.v2](https://pkg.go.dev/gopkg.in/natefinch/lumberjack.v2?tab=licenses) | v2.2.1 | MIT |
| [modernc.org/libc](https://pkg.go.dev/modernc.org/libc?tab=licenses) | v1.75.7 | BSD-3-Clause |
| [modernc.org/mathutil](https://pkg.go.dev/modernc.org/mathutil?tab=licenses) | v1.7.1 | BSD-3-Clause |
| [modernc.org/memory](https://pkg.go.dev/modernc.org/memory?tab=licenses) | v1.12.1 | BSD-3-Clause |
| [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite?tab=licenses) | v1.59.0 | BSD-3-Clause |
| [rsc.io/qr](https://pkg.go.dev/rsc.io/qr?tab=licenses) | v0.2.0 | BSD-3-Clause |

## Dashboard

The icons in web/index.html are from Lucide, Copyright (c) Lucide Icons and Contributors, ISC license,
https://lucide.dev/license.
