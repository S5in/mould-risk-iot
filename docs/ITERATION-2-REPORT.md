# Iteration 2 report: Minimum viable product

Student: Maksym · Project: Secure IoT Mould-Risk Monitoring Platform · Date: 30 Nov 2026 · Release: v0.2.0 · Deadline: 4 Jan 2027 (moved from 4 Dec 2026)

## Goal
Turn the Iteration 1 foundation into a working MVP:
- bring up the real sensor node
- calculate dew point and a mould-risk indicator
- serve the data through a REST API with login and strict organisation isolation
- show it on a phone-first web dashboard with 24-hour and 7-day charts

## What worked
- **Real hardware.** ESP32-DevKitC-32E and DFRobot SHT31 (`esp32-001`) publish every 30 s with their own MQTT login. Hardware tests H1–H4 and H6–H7 passed. An overnight run kept about 99.8% of expected readings once the node was on a wall charger (see TESTING.md, H8).
- **Risk model** (`internal/risk`). It calculates dew point (Magnus formula) and gives a low, medium or high level with plain-English reasons. Thresholds are configurable: 60% and 70% RH, plus a cold-surface check. Readings older than 10 minutes are marked "old data", so the dashboard never shows a stale reading as current.
- **REST API** (`services/api`, Go standard library router, pgx). It serves properties, rooms, raw readings, hourly averages for 7 days, the latest reading, risk and alerts. Every data query filters by `org_id`. Another organisation's IDs return 404, not 403, so the API does not even confirm they exist.
- **Login.**
  - Passwords are bcrypt (cost 12). An unknown email still runs a dummy bcrypt check, so response time doesn't reveal which emails exist. I measured 260 ms for an unknown email against 264 ms for a wrong password.
  - Tokens are HS256 JWTs that expire after 1 hour. The organisation comes from the signed token, never from the request.
  - Tests cover tampered tokens, `alg:none`, expired tokens and wrong-secret tokens.
- **Isolation proved against a real database.** Integration tests run in CI against TimescaleDB with two seeded organisations. They check that neither can read the other's properties, rooms, readings, hourly data, alerts or users.
- **Sustained-risk alerts.** An alert opens after 2 hours of continuous high risk and closes after 30 minutes below it. A gap over 10 minutes breaks a run, and stale data leaves the state unchanged. The rule is a pure function with 12 unit tests. A background checker applies it every minute.
- **Dashboard** (`web/`, React 19, TypeScript, Vite, Mantine, Recharts). It has:
  - a login page
  - a rooms page with risk badges, "Why?" reasons and an open-alerts banner
  - a room page with humidity and temperature charts for 24 hours (raw readings) or 7 days (hourly averages from TimescaleDB `time_bucket`)
  - the 60% and 70% thresholds drawn on the humidity chart, so the user can see *why* a room is rated as it is
- **Tested on a real phone** (iPhone 14 Pro Max). It found and fixed three problems:
  - iOS zooming in on inputs smaller than 16 px
  - the header scrolling out of reach
  - crowded and duplicated axis labels
- **One-command stack.** `docker compose up -d` runs TimescaleDB, Mosquitto, ingestion and the API. The API image is distroless and runs as non-root. Its port is bound to localhost only.
- **CI.** It runs on every push: gofmt, vet, unit and database tests, a firmware build, a dashboard lint and build, and gitleaks secret scanning.

## What did not work / not done
- **The 7-day chart is shown with simulated data.** The real board runs from my laptop, which is not on for a full week. `db/dev_week_demo.sql` puts 7 days of clearly labelled simulated data in a simulated room. The real board's history fills in whenever it runs. The fix is an always-on server in Iteration 3.
- **One property with one real node.** The spec's "two properties" demo uses the second organisation's simulated room. A second ESP32 is planned once it is soldered and boxed.
- **Not yet done** (from the step 4 limitations):
  - login rate limiting
  - token revocation
  - HTTPS and MQTT TLS
  - a breached-password check
- **H5 (Wi-Fi loss) is still not tested.** There is no local buffer on the node, so readings taken during an outage are lost.
- **No automated frontend tests.** The dashboard was checked by hand on a laptop and a phone (TESTING.md, D1–D8).
- **Alerts only appear on the dashboard.** There are no email or push notifications.
- **Plan change:** alerts were planned for Iteration 3 but I pulled them forward, because they fitted naturally after the risk endpoint.

## Problems and solutions
| Problem | Solution |
|---|---|
| PowerShell 5.1 mangled JSON quotes passed to `curl.exe` (wrong requests) | Used `Invoke-RestMethod` for manual API tests |
| Copied placeholder values (`YOUR_PASSWORD`) and a missing newline in `.env` broke the database URL and JWT secret | Read values straight from `.env` with one-liners; later moved the API into Compose so no URL is built by hand |
| Isolation test failed locally: seed readings were 12 days old, the test looked back 7 | Made the test look back 10 years; it checks isolation, not freshness |
| Room page showed a 502 | The API was not running; the Vite proxy reports this as 502 |
| 24-hour chart would have dropped about 7 hours of data | The cap was 2000 readings but a day at 30 s is 2880; raised it to 3000, and use hourly averages for longer ranges |
| Pages looked "cut off" on the iPhone | iOS auto-zooms on inputs under 16 px; set login inputs to 16 px (did not disable pinch zoom, which would hurt accessibility) |
| Back link scrolled out of reach on the phone | Sticky page headers and bigger tap targets |
| The ESP32 stopped sending after the laptop's IP changed | The broker address is fixed in the firmware; reserve the laptop's IP on the router (long term: a server with a fixed address) |

## What I learned
- **Security is mostly about where the data comes from.** Taking the organisation from a signed token, and filtering every query by it, removes a whole class of bugs. Tests against a real database are what make that claim believable.
- **Testing on a real device matters.** The iPhone found problems the desktop browser emulator could not show.
- **Choosing TimescaleDB paid off.** Hourly averages are one `time_bucket` query, not 20,000 points sent to a phone.

## Next steps
- **Iteration 3 (due 15 Feb 2027):**
  - an always-on server (VPS or Raspberry Pi) with HTTPS (Caddy) and MQTT over TLS
  - login rate limiting and token revocation
  - soldered nodes in a vented enclosure, with the sensor kept away from the ESP32's heat
  - a battery study using deep sleep and a longer interval, retuning the alert gap and the stale limit to match
  - a second node and property
  - test H5 and a local buffer
  - a small real-world pilot with written consent
- **Iteration 4 (due 16 Apr 2027):** evaluation, documentation and final report.
