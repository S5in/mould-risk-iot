# Test documentation (Iteration 1)

## Automated tests
Run from the repo root: `go test ./...`

| Package | What it checks | Needs services? |
|---|---|---|
| internal/telemetry | Topic parsing and reading validation: missing fields, unknown fields, temperature and humidity ranges, future timestamps, oversized payloads, bad JSON (12 cases) | No |
| internal/ingest | Handler outcomes with a fake store: stored, rejected (bad topic, bad JSON, out of range, missing field, future time, unknown device), duplicate, database failure; topic identity is passed to the store | No |
| internal/store | Real SQL against the database: insert, duplicate, unknown device, device under the wrong org | Yes: set `TEST_DB=1` and PGHOST, PGUSER, PGPASSWORD, PGDATABASE |

To run the database test against the Compose database:

    $env:TEST_DB="1"; $env:PGHOST="127.0.0.1"; $env:PGUSER="mould"; $env:PGDATABASE="mould"
$env:PGPASSWORD=((Get-Content .env | Where-Object { $_ -like 'POSTGRES_PASSWORD=*' }) -replace '^POSTGRES_PASSWORD=','')
go test ./internal/store -v

Compose does not publish a Postgres port unless your docker-compose.yml maps 5432; if it does not, the CI run (GitHub Actions, which uses a Timescale service container) is the evidence.

CI (`.github/workflows/ci.yml`) runs gofmt, go vet, migrations plus seed, go test with the database test enabled, a PlatformIO firmware build, and gitleaks secret scanning.

## Manual security tests (evidence for objective O6, first part)
| # | Test | Expected | Result |
|---|---|---|---|
| S1 | Connect with no username | Refused | evidence/testing1.png |
| S2 | Connect as sim-001 with a wrong password | `not Authorized` | evidence/testing1.png |
| S3 | sim-001 publishes to another device's topic | Message dropped by ACL | evidence/testing1.png |
| S4 | ingest tries to publish | Dropped by ACL | evidence/testing1.png |
| S5 | Valid reading via simulator | Row in `readings` | evidence/testing1.png |
| S6 | `simulator -bad` (humidity 150) | Ingestion logs `rejected`, no row | evidence/testing1.png |
| S7 | Unknown device key under a valid org | Rejected, no row | evidence/testing1.png |

## Data-path demo test
1. `docker compose up -d --build`
2. `go run ./services/simulator -count 5 -interval 2s`
3. `docker compose logs ingestion` shows `stored` lines.
4. `docker compose exec db psql -U <user> -d <db> -c "select device_time, temperature_c, humidity_rh from readings order by device_time desc limit 5;"`

## Known gaps (honest list)
- Wi-Fi loss recovery (H5) has not been tested on hardware yet.
- No local buffer: readings taken while Wi-Fi or the broker is down are lost.
- No TLS yet (planned Iteration 3). Passwords travel unencrypted on the local network.
- Broker restart and database outage behaviour are covered by reconnect code but not by an automated test.

## Hardware tests (Iteration 2, real node esp32-001)
Setup: ESP32-DevKitC-32E and DFRobot SHT31 on the home Wi-Fi, publishing every 30 s to Mosquitto on the development laptop, stored by the ingestion service. Plain MQTT on the home network; TLS is planned for Iteration 3.

| # | Test | What I did | Result | Evidence |
|---|---|---|---|---|
| H1 | Sensor check | Flashed tools/sensor-check (no network) | Temperature and humidity printed every 2 s (for example 16.05 C, 61.88 %RH) | done |
| H2 | End to end | Flashed the firmware, queried the database | Rows for esp32-001 stored; device_time and received_at about 50 ms apart | done |
| H3 | Live response | Breathed on and handled the sensor | Humidity rose to 68.9 %RH and temperature to 20.3 C in stored rows, then fell back | done |
| H4 | Broker restart | docker compose restart mosquitto while running | ESP32 logged rc=-4, retried about 5 s later and reconnected without a reset; readings resumed | done |
| H5 | Wi-Fi loss | Not tested yet | n/a | n/a |
| H6 | Wrong password | Changed the device password on the broker, restarted it | ESP32 logged rc=5 repeatedly, broker logged "not authorised", nothing stored; real password restored afterwards | done |
| H7 | Sensor unplugged | Pulled the SDA wire while running | "sensor read failed, skipping" twice, no rows stored for that period; recovered on the next tick after replugging | done |

### H8 Long run (13 Nov 20:25 to 14 Nov 10:50)
The node logged continuously overnight. 1,533 readings were stored against about 1,729 expected at one every 30 s (about 89%). Once on a stable USB wall charger (from about 23:28) 1,244 of about 1,246 expected readings arrived (about 99.8%).

| Gap | Cause |
|---|---|
| 1 h 17 min | Power bank switched itself off; moved to a wall charger |
| 15 min 56 s | Docker stopped (db and mosquitto exited with code 255); restarted by hand, then restart policies were added |
| 1 min 30 s and 1 min 10 s | Fault tests H7 and H6 |
| 1 min 27 s | Board rebooting on the charger |
| 1 min 4 s (02:03) | Not identified: one missed reading |

Lessons: a power bank can cut off a low-draw device; containers need restart policies; the firmware has no local buffer, so readings are lost while the broker or Wi-Fi is down.

# Iteration 2: API, security and dashboard tests

## Automated tests
Run from the repo root: `go test ./...` (database tests are skipped unless `TEST_DB=1`). CI runs everything, including the database tests against TimescaleDB with both dev organisations seeded (`seed_dev.sql`, `seed_dev_org2.sql`).

| Package | What it checks | Tests | Needs database? |
|---|---|---|---|
| internal/risk | Dew point against reference values and never above air temperature; low, medium and high levels with reasons; bad input refused | 5 | No |
| internal/auth | Short JWT secret refused; issue and verify round trip; expired, wrong-secret, tampered (org swapped) and `alg:none` tokens refused; garbage refused; bcrypt hash, check and password length rules | 9 | No |
| internal/alert | Alert rule: under 2 h high does not alert, 2 h opens, gaps over 10 min break a run, small gaps tolerated, brief dips do not close, 30 min recovery closes, stale data leaves state alone, bad config refused; checker opens then closes once and one failing room does not stop the others | 14 | No |
| internal/httpapi | Every data route needs a token; bad `Authorization` headers; login (case-insensitive email, identical 401 for wrong password and unknown email, bad bodies, 4 KB limit, wrong method); another org's IDs give 404; bad IDs; `hours` and `days` validation; empty results are `[]`; store errors give 500 with no detail leaked; risk levels, contents, stale flag and thresholds; alerts filtering | 37 | No (fakes) |
| internal/apistore | Real SQL: each org sees only its own properties, rooms, readings, hourly averages and alerts; email lookup ignores case; duplicate email refused across orgs; end-to-end HTTP isolation with real tokens; alert lifecycle | 8 | Yes |

The dashboard has no automated tests yet. CI checks it with `npm run lint` and `npm run build`; behaviour was checked by hand (D1–D8 below).

To run the database tests on your machine against the Compose database (port 5432 is published to localhost only):

    $env:TEST_DB="1"; $env:PGHOST="127.0.0.1"; $env:PGUSER="mould"; $env:PGDATABASE="mould"
    $env:PGPASSWORD=((Get-Content .env | Where-Object { $_ -like 'POSTGRES_PASSWORD=*' }) -replace '^POSTGRES_PASSWORD=','')
    go test ./internal/apistore -v

## Manual API and security tests
| # | Test | Expected | Result | Evidence |
|---|---|---|---|---|
| A1 | Login timing: unknown email vs existing email with wrong password | Same 401 body, similar time | 260 ms vs 264 ms, identical body | Measured 18 Nov (no screenshot) |
| A2 | Data endpoint with no token, then a valid token, then another org's property ID, then a tampered token | 401, 200, 404, 401 | As expected | evidence/api-org-isolation.png |
| A3 | `GET /v1/rooms/{id}/risk` on live data | Level, reasons, dew point, thresholds, disclaimer; old data flagged | Bedroom medium (stale), Living room low | evidence/api-risk.png |
| A4 | Alert demo: 2.5 h of 75% RH in other-org's Kitchen (`db/dev_alert_demo.sql`) | Alert opens within a minute; visible to other-org only | Alert opened; demo-org saw none | evidence/api-alert.png |
| A5 | Isolation tests in CI against TimescaleDB | All pass | Pass | evidence/ci-isolation-tests.png |
| A6 | Hourly endpoint: `days=40`, another org's room | 400, 404 | As expected | Covered by unit and database tests |

## Manual dashboard tests
Laptop: Chrome, `npm run dev`. Phone: iPhone 14 Pro Max on the same Wi-Fi, via the Vite dev server.

| # | Test | Expected | Result | Evidence |
|---|---|---|---|---|
| D1 | Sign in, wrong password, sign out | Error message on wrong password; sign out returns to login | As expected | evidence/dashboard-wrong-password.png |
| D2 | Rooms page with live board | Risk badge, current reading, "just now", Why? reasons | As expected | evidence/dashboard-rooms.png |
| D3 | Open alert | Red banner naming the room and property | As expected | evidence/dashboard-alert.png |
| D4 | Room page, 24 hours, real board | Humidity chart with 60% and 70% lines, temperature chart, tooltip | As expected | evidence/dashboard-room-chart.png |
| D5 | Room page, 7 days (simulated data from `db/dev_week_demo.sql`) | Hourly averages, one tick per day | As expected | evidence/dashboard-7day.png |
| D6 | Phone layout | No sideways scrolling, nothing cut off | **Failed at first**: iOS zoomed in after tapping the 14 px login inputs. Fixed with 16 px inputs; passes | evidence/dashboard-phone.jpg |
| D7 | Phone navigation after scrolling | Back link and buttons reachable | **Failed at first**: header scrolled away. Fixed with sticky headers; passes | evidence/dashboard-phone2.jpg |
| D8 | Expired or missing token (sign in, wait over 1 hour, press Refresh) | Sent back to login | As expected: signed out and returned to login | evidence/dashboard-session-expired.png |

## Known gaps (updated for Iteration 2)
- H5 (Wi-Fi loss) still not tested on hardware; no local buffer on the node.
- No TLS for MQTT or HTTP yet (Iteration 3). Local network only.
- No login rate limiting or token revocation yet (Iteration 3). Tokens expire after 1 hour.
- The 7-day chart was demonstrated with simulated data; the real node does not run for a full week from a laptop.
- No automated dashboard tests.
