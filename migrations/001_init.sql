CREATE TABLE users (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT NOT NULL CHECK (btrim(name) <> ''),
    role        TEXT NOT NULL CHECK (role IN ('admin', 'mentor', 'student')),
    discord_id  TEXT UNIQUE,
    token_hash  TEXT NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE courses (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title TEXT NOT NULL CHECK (btrim(title) <> '')
);

CREATE TABLE groups (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id BIGINT NOT NULL REFERENCES courses,
    name      TEXT NOT NULL CHECK (btrim(name) <> '')
);

CREATE TABLE group_members (
    group_id BIGINT NOT NULL REFERENCES groups,
    user_id  BIGINT NOT NULL REFERENCES users,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX ON group_members (user_id);

CREATE TABLE assignments (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id    BIGINT NOT NULL REFERENCES groups,
    title       TEXT NOT NULL CHECK (btrim(title) <> ''),
    due_at      TIMESTAMPTZ NOT NULL,
    created_by  BIGINT NOT NULL REFERENCES users,
    reminded_at TIMESTAMPTZ
);
CREATE INDEX ON assignments (group_id);
CREATE INDEX ON assignments (due_at) WHERE reminded_at IS NULL;

CREATE TABLE submissions (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assignment_id BIGINT NOT NULL REFERENCES assignments,
    student_id    BIGINT NOT NULL REFERENCES users,
    content       TEXT NOT NULL,
    version       INT NOT NULL DEFAULT 1 CHECK (version > 0),
    submitted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    late          BOOLEAN NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'approved', 'needs_changes')),
    feedback      TEXT NOT NULL DEFAULT '',
    reviewed_by   BIGINT REFERENCES users,
    -- One submission per student per assignment, even under concurrency.
    UNIQUE (assignment_id, student_id),
    CHECK ((status = 'pending') = (reviewed_by IS NULL))
);
CREATE INDEX ON submissions (student_id, submitted_at);

-- History of reviews, so mentor counts survive resubmissions.
CREATE TABLE reviews (
    submission_id BIGINT NOT NULL REFERENCES submissions,
    version       INT NOT NULL,
    mentor_id     BIGINT NOT NULL REFERENCES users,
    reviewed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (submission_id, version)
);
CREATE INDEX ON reviews (mentor_id);

CREATE TABLE study_sessions (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups,
    title    TEXT NOT NULL CHECK (btrim(title) <> ''),
    held_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX ON study_sessions (group_id);

CREATE TABLE attendance (
    session_id BIGINT NOT NULL REFERENCES study_sessions,
    student_id BIGINT NOT NULL REFERENCES users,
    PRIMARY KEY (session_id, student_id)
);
CREATE INDEX ON attendance (student_id);

