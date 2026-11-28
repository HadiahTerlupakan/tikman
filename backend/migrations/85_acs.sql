-- Native ACS (TR-069). AutoMigrate builds the tables from
-- internal/models/acs.go; this adds the foreign keys.

ALTER TABLE acs_devices DROP CONSTRAINT IF EXISTS acs_devices_ont_fk;
ALTER TABLE acs_devices ADD CONSTRAINT acs_devices_ont_fk
    FOREIGN KEY (ont_id) REFERENCES onts(id) ON DELETE SET NULL;

ALTER TABLE acs_parameters DROP CONSTRAINT IF EXISTS acs_parameters_device_fk;
ALTER TABLE acs_parameters ADD CONSTRAINT acs_parameters_device_fk
    FOREIGN KEY (device_id) REFERENCES acs_devices(id) ON DELETE CASCADE;

ALTER TABLE acs_tasks DROP CONSTRAINT IF EXISTS acs_tasks_device_fk;
ALTER TABLE acs_tasks ADD CONSTRAINT acs_tasks_device_fk
    FOREIGN KEY (device_id) REFERENCES acs_devices(id) ON DELETE CASCADE;

ALTER TABLE acs_events DROP CONSTRAINT IF EXISTS acs_events_device_fk;
ALTER TABLE acs_events ADD CONSTRAINT acs_events_device_fk
    FOREIGN KEY (device_id) REFERENCES acs_devices(id) ON DELETE CASCADE;
