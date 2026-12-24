ALTER TABLE fault_pages
 ADD COLUMN correct boolean,
 ADD COLUMN reviewed_by text,
 ADD COLUMN reviewed_at timestamptz,
 ADD FOREIGN KEY (tenant_id, reviewed_by) REFERENCES directory,
 ADD CHECK ((correct IS NULL) = (reviewed_by IS NULL) AND (correct IS NULL) = (reviewed_at IS NULL));
