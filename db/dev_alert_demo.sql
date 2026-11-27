-- DEV ONLY: fake 2.5 hours of very humid air (75% RH, 20 C) in other-org's
-- simulated Kitchen (device sim-002), one reading every 30 s up to now.
-- Within a minute the API's alert checker should open an alert for it.
-- Re-running is safe (existing readings are skipped). Remove with
-- db/dev_alert_demo_undo.sql.
INSERT INTO readings (device_id, org_id, room_id, device_time, temperature_c, humidity_rh)
SELECT d.id, d.org_id, d.room_id, g, 20, 75
  FROM devices d
  JOIN organisations o ON o.id = d.org_id
 CROSS JOIN generate_series(date_trunc('second', now()) - interval '150 minutes',
                            date_trunc('second', now()),
                            interval '30 seconds') AS g
 WHERE o.slug = 'other-org' AND d.device_key = 'sim-002'
ON CONFLICT DO NOTHING;
