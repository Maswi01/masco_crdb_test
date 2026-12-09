-- Mandate top-up support.
-- A top-up supersedes the Active mandate: the old row becomes 'Completed' and a new Active row
-- reusing the same request_id is inserted (topped_up_from_id links the chain).
-- request_id therefore stops being globally unique; uniqueness is enforced for Active rows only,
-- so callbacks and payments always resolve to a single current mandate.
-- Safe to re-run. Take a backup first.

-- 1. Drop the single-column UNIQUE index on request_id (name differs per install).
SET @idx := (
  SELECT INDEX_NAME FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates'
    AND NON_UNIQUE = 0 AND INDEX_NAME <> 'PRIMARY'
  GROUP BY INDEX_NAME
  HAVING COUNT(*) = 1 AND MAX(COLUMN_NAME = 'request_id') = 1
  LIMIT 1
);
SET @sql := IF(@idx IS NULL, 'DO 0', CONCAT('ALTER TABLE mandates DROP INDEX `', @idx, '`'));
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 2. Plain index to keep request_id lookups fast.
SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.STATISTICS
          WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates' AND INDEX_NAME = 'idx_mandates_request_id'),
  'DO 0',
  'ALTER TABLE mandates ADD INDEX idx_mandates_request_id (request_id)'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 3. Link to the mandate this one replaced.
SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.COLUMNS
          WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates' AND COLUMN_NAME = 'topped_up_from_id'),
  'DO 0',
  'ALTER TABLE mandates ADD COLUMN topped_up_from_id INT NULL'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 4. At most one Active mandate per request_id (NULLs are exempt from UNIQUE).
SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.COLUMNS
          WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates' AND COLUMN_NAME = 'active_request_id'),
  'DO 0',
  'ALTER TABLE mandates ADD COLUMN active_request_id VARCHAR(64) GENERATED ALWAYS AS (IF(status = ''Active'', request_id, NULL)) STORED, ADD UNIQUE KEY uq_mandates_active_request_id (active_request_id)'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 5. Permissions (the backend also seeds these at startup).
INSERT INTO permissions (name, resource, action, description)
SELECT 'Restructure Mandate', 'mandates', 'topup', 'Restructure an active mandate' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'mandates' AND action = 'topup');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Mandate Status Lookup', 'mandates', 'status', 'Query mandate status from CRDB' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'mandates' AND action = 'status');

UPDATE permissions SET name = 'Restructure Mandate', description = 'Restructure an active mandate'
WHERE resource = 'mandates' AND action = 'topup';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) IN ('system admin', 'director')
  AND pm.resource = 'mandates' AND pm.action IN ('topup', 'status')
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) = 'operator' AND pm.resource = 'mandates' AND pm.action = 'status'
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);
