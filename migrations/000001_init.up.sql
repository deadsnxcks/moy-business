



CREATE TABLE positions (
    id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    first_name    TEXT NOT NULL,
    last_name     TEXT NOT NULL,
    patronymic    TEXT,
    role          TEXT NOT NULL CHECK (role IN ('ADMIN', 'EMPLOYEE')),
    position_id   UUID REFERENCES positions (id),
    email         TEXT UNIQUE,
    password_hash TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),


    CONSTRAINT users_credentials_pair CHECK ((email IS NULL) = (password_hash IS NULL))
);

CREATE TABLE invitations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX invitations_user_id_idx ON invitations (user_id);

CREATE TABLE sessions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users (id),
    scope         TEXT NOT NULL CHECK (scope IN ('PRE_ONBOARDING', 'FULL')),
    invitation_id UUID REFERENCES invitations (id),
    token_hash    TEXT NOT NULL UNIQUE,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE files (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    storage_key   TEXT NOT NULL UNIQUE,
    original_name TEXT NOT NULL,
    mime_type     TEXT NOT NULL,
    size_bytes    BIGINT NOT NULL CHECK (size_bytes > 0),
    sha256        TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE routes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    position_id UUID NOT NULL UNIQUE REFERENCES positions (id),
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE modules (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    route_id         UUID NOT NULL REFERENCES routes (id),
    code             TEXT NOT NULL,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    sort_order       INT NOT NULL,
    is_pre_onboarding BOOLEAN NOT NULL DEFAULT FALSE,
    requires_quiz    BOOLEAN NOT NULL DEFAULT TRUE,

    UNIQUE (route_id, code),
    UNIQUE (route_id, sort_order)
);

CREATE TABLE lessons (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_id               UUID NOT NULL REFERENCES modules (id),
    title                   TEXT NOT NULL,
    type                    TEXT NOT NULL CHECK (type IN ('ARTICLE', 'PDF')),
    content                 TEXT,
    file_id                 UUID REFERENCES files (id),
    sort_order              INT NOT NULL,
    requires_acknowledgement BOOLEAN NOT NULL DEFAULT FALSE,
    version                 INT NOT NULL DEFAULT 1,
    index_status            TEXT NOT NULL DEFAULT 'PENDING'
                                CHECK (index_status IN ('PENDING', 'READY', 'ERROR')),
    index_error             TEXT,
    deleted_at              TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT lessons_payload CHECK (
        (type = 'PDF' AND file_id IS NOT NULL AND content IS NULL)
        OR (type = 'ARTICLE' AND content IS NOT NULL AND file_id IS NULL)
    )
);



CREATE UNIQUE INDEX lessons_module_order_active_uniq
    ON lessons (module_id, sort_order)
    WHERE deleted_at IS NULL;

CREATE INDEX lessons_module_id_idx ON lessons (module_id);

CREATE TABLE lesson_versions (
    lesson_id  UUID NOT NULL REFERENCES lessons (id),
    version    INT NOT NULL,
    title      TEXT NOT NULL,
    content    TEXT,
    file_id    UUID REFERENCES files (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (lesson_id, version)
);

CREATE TABLE lesson_images (
    lesson_id UUID NOT NULL,
    version   INT NOT NULL,
    file_id   UUID NOT NULL REFERENCES files (id),

    PRIMARY KEY (lesson_id, version, file_id),
    FOREIGN KEY (lesson_id, version) REFERENCES lesson_versions (lesson_id, version)
);

CREATE TABLE quizzes (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_id     UUID NOT NULL UNIQUE REFERENCES modules (id),
    title         TEXT NOT NULL,
    passing_score INT NOT NULL CHECK (passing_score BETWEEN 1 AND 100),
    version       INT NOT NULL DEFAULT 1,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE questions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quiz_id     UUID NOT NULL REFERENCES quizzes (id),
    text        TEXT NOT NULL,
    explanation TEXT NOT NULL DEFAULT '',
    lesson_id   UUID REFERENCES lessons (id),
    sort_order  INT NOT NULL
);

CREATE INDEX questions_quiz_id_idx ON questions (quiz_id);

CREATE TABLE question_options (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id UUID NOT NULL REFERENCES questions (id),
    text        TEXT NOT NULL,
    is_correct  BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order  INT NOT NULL
);

CREATE INDEX question_options_question_id_idx ON question_options (question_id);

CREATE TABLE enrollments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id),
    route_id     UUID NOT NULL REFERENCES routes (id),
    status       TEXT NOT NULL CHECK (status IN (
        'PRE_ONBOARDING', 'IN_PROGRESS', 'PENDING_REVIEW', 'REWORK', 'COMPLETED'
    )),
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);


CREATE UNIQUE INDEX enrollments_one_active
    ON enrollments (user_id)
    WHERE completed_at IS NULL;

CREATE TABLE module_progress (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    enrollment_id       UUID NOT NULL REFERENCES enrollments (id),
    module_id           UUID NOT NULL REFERENCES modules (id),
    cycle_number        INT NOT NULL DEFAULT 1,
    started_at          TIMESTAMPTZ,
    completed_at        TIMESTAMPTZ,
    completed_step_count INT,

    UNIQUE (enrollment_id, module_id, cycle_number)
);

CREATE TABLE lesson_progress (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_progress_id UUID NOT NULL REFERENCES module_progress (id),
    lesson_id          UUID NOT NULL REFERENCES lessons (id),
    completed_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (module_progress_id, lesson_id)
);

CREATE TABLE document_acknowledgements (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users (id),
    module_progress_id UUID NOT NULL REFERENCES module_progress (id),
    lesson_id          UUID NOT NULL REFERENCES lessons (id),
    document_version   INT NOT NULL,
    acknowledged_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (module_progress_id, lesson_id, document_version)
);

CREATE TABLE quiz_attempts (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    module_progress_id UUID NOT NULL REFERENCES module_progress (id),
    quiz_id            UUID NOT NULL REFERENCES quizzes (id),
    status             TEXT NOT NULL CHECK (status IN ('IN_PROGRESS', 'COMPLETED', 'ABANDONED')),
    snapshot           JSONB NOT NULL,
    answers            JSONB NOT NULL DEFAULT '{}'::jsonb,
    passing_score      INT NOT NULL,
    total_questions    INT NOT NULL,
    correct_answers    INT,
    score              NUMERIC(5, 2),
    is_passed          BOOLEAN,
    started_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at       TIMESTAMPTZ
);

CREATE INDEX quiz_attempts_module_progress_id_idx ON quiz_attempts (module_progress_id);


CREATE UNIQUE INDEX quiz_attempts_one_active
    ON quiz_attempts (module_progress_id, quiz_id)
    WHERE status = 'IN_PROGRESS';

CREATE TABLE adaptation_decisions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    enrollment_id UUID NOT NULL REFERENCES enrollments (id),
    admin_id      UUID NOT NULL REFERENCES users (id),
    type          TEXT NOT NULL CHECK (type IN ('APPROVED', 'REWORK_REQUIRED')),
    module_id     UUID REFERENCES modules (id),
    reason        TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT decisions_rework_requires_module CHECK (
        (type = 'APPROVED' AND module_id IS NULL)
        OR (type = 'REWORK_REQUIRED' AND module_id IS NOT NULL AND reason IS NOT NULL)
    )
);

CREATE INDEX adaptation_decisions_enrollment_id_idx ON adaptation_decisions (enrollment_id);

CREATE TABLE messages (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id),
    role       TEXT NOT NULL CHECK (role IN ('USER', 'ASSISTANT')),
    content    TEXT NOT NULL,
    sources    JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX messages_user_id_created_at_idx ON messages (user_id, created_at);
