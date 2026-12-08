-- Dedicated permissions for sensitive operations that were previously all gated by system.read.
-- The backend runs the same statements idempotently at startup (EnsureSecurityPermissions);
-- this file is provided for DBAs who prefer to apply and review the change manually.
-- It only adds rows. Nothing is deleted or altered.

INSERT INTO permissions (name, resource, action, description)
SELECT 'Terminal Access', 'system', 'terminal', 'Execute commands from the server terminal' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'system' AND action = 'terminal');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Deploy System', 'system', 'deploy', 'Deploy backend and frontend builds' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'system' AND action = 'deploy');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Restart Services', 'system', 'restart', 'Restart backend and IPsec services' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'system' AND action = 'restart');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Configure System', 'system', 'config', 'Modify IPsec tunnel configuration and secrets' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'system' AND action = 'config');

INSERT INTO permissions (name, resource, action, description)
SELECT 'Manage Branches', 'branches', 'manage', 'Create and modify branches' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE resource = 'branches' AND action = 'manage');

-- System Admin receives all sensitive system permissions.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) = 'system admin'
  AND ((pm.resource = 'system' AND pm.action IN ('terminal', 'deploy', 'restart', 'config'))
       OR (pm.resource = 'branches' AND pm.action = 'manage'))
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);

-- Director keeps the ability to create branches.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, pm.id FROM roles r, permissions pm
WHERE LOWER(r.name) = 'director' AND pm.resource = 'branches' AND pm.action = 'manage'
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND rp.permission_id = pm.id);

-- Rollback (not run automatically):
-- DELETE rp FROM role_permissions rp JOIN permissions pm ON pm.id = rp.permission_id
--   WHERE (pm.resource = 'system' AND pm.action IN ('terminal','deploy','restart','config')) OR (pm.resource = 'branches' AND pm.action = 'manage');
-- DELETE FROM permissions WHERE (resource = 'system' AND action IN ('terminal','deploy','restart','config')) OR (resource = 'branches' AND action = 'manage');
