-- DEV ONLY: remove what dev_alert_demo.sql added (readings at exactly 75% RH
-- and 20 C from sim-002) and the alerts in that room.
DELETE FROM alerts a
 USING devices d JOIN organisations o ON o.id = d.org_id
 WHERE o.slug = 'other-org' AND d.device_key = 'sim-002' AND a.room_id = d.room_id;

DELETE FROM readings r
 USING devices d JOIN organisations o ON o.id = d.org_id
 WHERE o.slug = 'other-org' AND d.device_key = 'sim-002'
   AND r.device_id = d.id AND r.humidity_rh = 75 AND r.temperature_c = 20;
