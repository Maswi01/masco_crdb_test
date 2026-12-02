-- Migration script to add multi-branch support to roles
-- Adds the can_have_multiple_branches column to the roles table

-- Add the can_have_multiple_branches column (if it doesn't exist)
ALTER TABLE roles ADD COLUMN can_have_multiple_branches BOOLEAN DEFAULT FALSE;

-- Update existing Zonal Manager role to enable multi-branch assignment
UPDATE roles 
SET can_have_multiple_branches = TRUE 
WHERE name = 'Zonal Manager';

-- Update General Manager role to enable multi-branch assignment (if it exists)
UPDATE roles 
SET can_have_multiple_branches = TRUE 
WHERE name LIKE '%General Manager%';
