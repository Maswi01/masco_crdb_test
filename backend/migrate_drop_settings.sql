-- Remove settings table because CRDB/DB/JWT configuration is now environment-only.
-- Safe to run multiple times.
DROP TABLE IF EXISTS settings;
