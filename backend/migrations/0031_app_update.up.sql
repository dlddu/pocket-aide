CREATE TABLE IF NOT EXISTS app_releases (
    version_code INTEGER PRIMARY KEY,
    version_name TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    size INTEGER NOT NULL,
    min_sdk INTEGER NOT NULL,
    commit_sha TEXT NOT NULL,
    run_id TEXT NOT NULL,
    available INTEGER NOT NULL DEFAULT 1,
    published_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_app_releases_available_version ON app_releases(available, version_code);

CREATE TABLE IF NOT EXISTS app_installations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    installation_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    version_code INTEGER NOT NULL,
    version_name TEXT NOT NULL,
    sdk_int INTEGER NOT NULL,
    direct_update INTEGER NOT NULL DEFAULT 0,
    reported_at INTEGER NOT NULL,
    UNIQUE (user_id, installation_id)
);

CREATE TABLE IF NOT EXISTS app_update_requests (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    installation_ref INTEGER NOT NULL REFERENCES app_installations(id) ON DELETE CASCADE,
    from_version INTEGER NOT NULL,
    target_version INTEGER NOT NULL REFERENCES app_releases(version_code),
    source TEXT NOT NULL CHECK (source IN ('app', 'agent')),
    requester TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'REQUESTED'
        CHECK (state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER', 'INSTALLED', 'FAILED', 'CANCELLED', 'EXPIRED')),
    reason TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_app_update_requests_active
    ON app_update_requests(installation_ref) WHERE state IN ('REQUESTED', 'DOWNLOADING', 'AWAITING_USER');
CREATE INDEX IF NOT EXISTS idx_app_update_requests_user_created ON app_update_requests(user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_app_update_requests_target ON app_update_requests(target_version);
CREATE INDEX IF NOT EXISTS idx_app_update_requests_installation ON app_update_requests(installation_ref);
