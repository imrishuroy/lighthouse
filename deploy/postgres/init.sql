-- Runs once, when Postgres starts on an empty data folder.
-- One server on a laptop, and a database per service.
CREATE DATABASE identity;

-- Roles for the identity service: owner for schema changes, app for runtime queries.
CREATE ROLE identity_owner LOGIN PASSWORD 'identity_owner';
CREATE ROLE identity_app   LOGIN PASSWORD 'identity_app';

GRANT CONNECT ON DATABASE identity TO identity_owner, identity_app;

\c identity

GRANT CREATE, USAGE ON SCHEMA public TO identity_owner;
GRANT USAGE         ON SCHEMA public TO identity_app;

-- Tables identity_owner creates are automatically readable/writable by identity_app.
ALTER DEFAULT PRIVILEGES FOR ROLE identity_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO identity_app;
