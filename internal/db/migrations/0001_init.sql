CREATE TABLE videos (
    id            INTEGER PRIMARY KEY,
    root          TEXT    NOT NULL,
    rel_path      TEXT    NOT NULL,
    dir           TEXT    NOT NULL,
    name          TEXT    NOT NULL,
    size          INTEGER NOT NULL DEFAULT 0,
    mtime         INTEGER NOT NULL DEFAULT 0,
    fingerprint   TEXT    NOT NULL DEFAULT '',
    duration      REAL    NOT NULL DEFAULT 0,
    width         INTEGER NOT NULL DEFAULT 0,
    height        INTEGER NOT NULL DEFAULT 0,
    video_codec   TEXT    NOT NULL DEFAULT '',
    audio_codec   TEXT    NOT NULL DEFAULT '',
    container     TEXT    NOT NULL DEFAULT '',
    bitrate       INTEGER NOT NULL DEFAULT 0,
    pix_fmt       TEXT    NOT NULL DEFAULT '',
    color_transfer  TEXT  NOT NULL DEFAULT '',
    color_primaries TEXT  NOT NULL DEFAULT '',
    hdr           TEXT    NOT NULL DEFAULT '',
    interlaced    INTEGER NOT NULL DEFAULT 0,
    probe_error   TEXT    NOT NULL DEFAULT '',
    missing       INTEGER NOT NULL DEFAULT 0,
    preview_state TEXT    NOT NULL DEFAULT 'pending',
    preview_error TEXT    NOT NULL DEFAULT '',
    rating        INTEGER NOT NULL DEFAULT 0,
    favorite      INTEGER NOT NULL DEFAULT 0,
    position      REAL    NOT NULL DEFAULT 0,
    last_watched  INTEGER,
    watched       INTEGER NOT NULL DEFAULT 0,
    UNIQUE (root, rel_path)
);
CREATE INDEX videos_fingerprint ON videos (fingerprint);
CREATE INDEX videos_root_dir ON videos (root, dir);

CREATE TABLE tags (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE video_tags (
    video_id INTEGER NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (video_id, tag_id)
);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE sessions (
    token      TEXT PRIMARY KEY,
    expires_at INTEGER NOT NULL
);

CREATE VIRTUAL TABLE video_fts USING fts5(name, path, tags, tokenize='trigram');
