-- DEV ONLY: remove what dev_week_demo.sql added: the last 8 days of readings
-- from demo-org's simulated device sim-001. Real boards are not touched.
DELETE FROM readings r
 USING devices d, organisations o
 WHERE r.device_id = d.id AND d.org_id = o.id
   AND o.slug = 'demo-org' AND d.device_key = 'sim-001'
   AND r.device_time >= now() - interval '8 days';