-- DEV ONLY: 7 days of simulated readings for demo-org's Living room
-- (simulated device sim-001), one every 30 s up to now, so the 7-day chart
-- can be built and shown before a real board has run for a week.
-- Pattern: heating morning and evening, a humid spike after the morning
-- shower and while cooking, damper at night. Short spikes only, so no alert.
-- Re-running is safe (existing readings are skipped). Remove with
-- db/dev_week_demo_undo.sql.
INSERT INTO readings (device_id, org_id, room_id, device_time, temperature_c, humidity_rh)
SELECT d.id, d.org_id, d.room_id, t,
       round((16.5
         + CASE WHEN h BETWEEN 6.5 AND 9   THEN 4 * least(1, (h - 6.5) * 2)   -- morning heating
                WHEN h BETWEEN 17  AND 23  THEN 4 * least(1, (h - 17) * 2)    -- evening heating
                ELSE 0 END
         + 0.3 * sin(extract(epoch FROM t) / 900))::numeric, 1)::float8,
       round(least(95, 58
         + 4 * cos((h - 4) / 24 * 2 * pi())                                   -- damper at night
         + CASE WHEN h BETWEEN 7.5 AND 8.2   THEN 12 ELSE 0 END               -- shower
         + CASE WHEN h BETWEEN 18.5 AND 19.3 THEN 8  ELSE 0 END               -- cooking
         + 2 * sin(extract(epoch FROM t) / 3600 / 7)                          -- day-to-day drift
         + 0.4 * sin(extract(epoch FROM t) / 300))::numeric, 1)::float8
  FROM devices d
  JOIN organisations o ON o.id = d.org_id
 CROSS JOIN generate_series(date_trunc('second', now()) - interval '7 days',
                            date_trunc('second', now()),
                            interval '30 seconds') AS t
 CROSS JOIN LATERAL (SELECT extract(hour FROM t AT TIME ZONE 'Europe/Dublin')
                          + extract(minute FROM t AT TIME ZONE 'Europe/Dublin') / 60 AS h) AS local
 WHERE o.slug = 'demo-org' AND d.device_key = 'sim-001'
ON CONFLICT DO NOTHING;