-- Stub for Supabase-managed auth schema so sqlc can resolve foreign keys and auth.uid()
CREATE SCHEMA IF NOT EXISTS auth;

CREATE TABLE auth.users (
    id UUID PRIMARY KEY
);

CREATE OR REPLACE FUNCTION auth.uid()
RETURNS UUID
LANGUAGE sql
STABLE
AS $$
    SELECT NULL::uuid;
$$;
