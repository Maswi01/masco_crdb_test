-- Mandate restructure support (single migration for fresh installs and for databases that already ran the
-- earlier "top-up" migration). A restructure supersedes the Active mandate: the old row becomes 'Cancelled' and
-- a new 'Waiting Approval' row under the new request_id CRDB issued is inserted and becomes Active once the customer
-- approves (restructured_from_id links the chain).
-- request_id is therefore no longer globally unique; uniqueness is enforced for Active rows only.
-- Safe to re-run. Take a backup first. Audit log history is left untouched.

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

-- 3. Link to the mandate this one replaced: rename the old topped_up_from_id column, or add a new one.
SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.COLUMNS
          WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates' AND COLUMN_NAME = 'restructured_from_id'),
  'DO 0',
  IF(
    EXISTS (SELECT 1 FROM information_schema.COLUMNS
            WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'mandates' AND COLUMN_NAME = 'topped_up_from_id'),
    'ALTER TABLE mandates CHANGE topped_up_from_id restructured_from_id INT NULL',
    'ALTER TABLE mandates ADD COLUMN restructured_from_id INT NULL'
  )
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

-- 5. Permissions. Rename an existing mandates.topup row in place when mandates.restructure does not exist yet.
UPDATE permissions SET action = 'restructure', name = 'Restructure Mandate', description = 'Restructure an active mandate'
WHERE resource = 'mandates' AND action = 'topup'
  AND NOT EXISTS (SELECT 1 FROM (SELECT 1 FROM permissions WHERE resource = 'mandates' AND action = 'restructure') x);

INSERT INTO permissions (name, resource, action, description)
SELECT 'Restructure Mandate', 'mandates', 'restructure', 'Restructure an active mandate' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'mandates' AND action = 'restructure');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Mandate Status Lookup', 'mandates', 'status', 'Query mandate status from CRDB' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'mandates' AND action = 'status');

-- 6. If both rows existed (the backend seeded the new one first), carry grants over and drop the old row.
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id
FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.resource = 'mandates' AND op.action = 'topup'
JOIN permissions np ON np.resource = 'mandates' AND np.action = 'restructure'
WHERE NOT EXISTS (SELECT 1 FROM role_permissions x WHERE x.role_id = rp.role_id AND x.permission_id = np.id);

SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'user_permissions'),
  'INSERT INTO user_permissions (user_id, permission_id)
     SELECT up.user_id, np.id FROM user_permissions up
     JOIN permissions op ON op.id = up.permission_id AND op.resource = ''mandates'' AND op.action = ''topup''
     JOIN permissions np ON np.resource = ''mandates'' AND np.action = ''restructure''
     WHERE NOT EXISTS (SELECT 1 FROM user_permissions x WHERE x.user_id = up.user_id AND x.permission_id = np.id)',
  'DO 0'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

DELETE rp FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.resource = 'mandates' AND op.action = 'topup';

SET @sql := IF(
  EXISTS (SELECT 1 FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'user_permissions'),
  'DELETE up FROM user_permissions up JOIN permissions op ON op.id = up.permission_id AND op.resource = ''mandates'' AND op.action = ''topup''',
  'DO 0'
);
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

DELETE FROM permissions WHERE resource = 'mandates' AND action = 'topup';

-- 7. Default grants (the backend also seeds these at startup).
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) IN ('system admin', 'director')
  AND pm.resource = 'mandates' AND pm.action IN ('restructure', 'status')
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) = 'operator' AND pm.resource = 'mandates' AND pm.action = 'status'
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);
