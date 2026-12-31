-- 0005_drop_is_user.sql
-- Simplify core.users: auth_user_id IS NOT NULL distinguishes registered users from guests.

ALTER TABLE core.users DROP CONSTRAINT IF EXISTS chk_registered_has_auth;
ALTER TABLE core.users DROP COLUMN IF EXISTS is_user;
