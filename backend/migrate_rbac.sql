-- Migration script to populate RBAC tables if empty
-- This script creates system roles and permissions for the application

-- 1. Insert permissions (if not exists)
INSERT IGNORE INTO permissions (name, resource, action, description)
VALUES
  ('Create Mandate', 'mandates', 'create', 'Create new mandates'),
  ('Liquidate Mandate', 'mandates', 'liquidate', 'Liquidate mandates'),
  ('Read Customers', 'customers', 'read', 'View customer information'),
  ('Create Customer', 'customers', 'create', 'Register new customers'),
  ('Edit Customer', 'customers', 'edit', 'Edit customer details'),
  ('Fetch Customer Status', 'customers', 'fetch_status', 'Fetch current account status from CRDB'),
  ('Read Reports', 'reports', 'read', 'View all reports'),
  ('Manage Users', 'users', 'manage', 'Create and manage users'),
  ('Manage Roles', 'roles', 'manage', 'Create and manage roles'),
  ('Read System', 'system', 'read', 'View system status and controls'),
  ('Read Settings', 'settings', 'read', 'View settings');

-- 2. Insert system roles (if not exists)
INSERT IGNORE INTO roles (name, description, is_system)
VALUES
  ('System Admin', 'Full access to all features', 1),
  ('Director', 'Can manage mandates, customers, and reports', 1),
  ('User Manager', 'Can manage users and roles', 1),
  ('Operator', 'Can create mandates and view reports', 1),
  ('Viewer', 'Can view reports and dashboards only', 1);

-- 3. Assign all permissions to System Admin (role_id = 1)
-- First get all permission IDs and insert them for System Admin
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT 1, id FROM permissions;

-- 4. Assign permissions to Director (role_id = 2) - all except user/role management
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT 2, id FROM permissions WHERE resource NOT IN ('users', 'roles');

-- 5. Assign permissions to User Manager (role_id = 3) - user and role management only
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT 3, id FROM permissions WHERE resource IN ('users', 'roles');

-- 6. Assign permissions to Operator (role_id = 4) - create/edit mandates, read customers/reports, fetch/edit customers
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT 4, id FROM permissions WHERE 
  (resource = 'mandates' AND action = 'create') OR
  (resource = 'customers' AND action IN ('read', 'create', 'edit', 'fetch_status')) OR
  (resource = 'reports' AND action = 'read');

-- 7. Assign permissions to Viewer (role_id = 5) - read only
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT 5, id FROM permissions WHERE action IN ('read', 'liquidate');

-- 8. Assign System Admin role to the first user (id = 1)
-- Only do this if the user doesn't already have a role
INSERT IGNORE INTO user_roles (user_id, role_id)
SELECT 1, 1 FROM users u WHERE u.id = 1 AND NOT EXISTS (
  SELECT 1 FROM user_roles ur WHERE ur.user_id = 1
);

-- 9. Set user branch access to NULL (all branches) if not set
INSERT IGNORE INTO user_branch_access (user_id, branch_id)
SELECT u.id, NULL FROM users u 
WHERE u.deleted_at IS NULL 
  AND NOT EXISTS (SELECT 1 FROM user_branch_access uba WHERE uba.user_id = u.id);

-- Display summary
SELECT 'RBAC Migration Complete!' as status;
SELECT COUNT(*) as permission_count FROM permissions;
SELECT COUNT(*) as role_count FROM roles;
SELECT COUNT(*) as user_role_count FROM user_roles;
SELECT COUNT(*) as branch_access_count FROM user_branch_access;
