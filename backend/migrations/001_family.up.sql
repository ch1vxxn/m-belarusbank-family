CREATE TABLE children (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    age INTEGER NOT NULL CHECK (age BETWEEN 7 AND 17),
    initials TEXT NOT NULL,
    age_group TEXT NOT NULL CHECK (age_group IN ('7-13', '14-17')),
    balance_cents INTEGER NOT NULL DEFAULT 0 CHECK (balance_cents >= 0)
);

CREATE TABLE cards (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    subtitle TEXT NOT NULL,
    balance_cents INTEGER NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
    design TEXT NOT NULL CHECK (design IN ('default', 'emerald', 'sunset', 'sky', 'glass', 'silver')),
    masked_number TEXT NOT NULL,
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    payment_system TEXT NOT NULL DEFAULT 'VISA'
);

CREATE TABLE transfers (
    id INTEGER PRIMARY KEY,
    card_id INTEGER NOT NULL REFERENCES cards(id),
    child_id TEXT NOT NULL REFERENCES children(id),
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX transfers_child_id ON transfers(child_id, id DESC);

CREATE TABLE money_requests (
    id INTEGER PRIMARY KEY,
    child_id TEXT NOT NULL REFERENCES children(id),
    amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved'))
);

INSERT INTO cards (id, title, subtitle, balance_cents, design, masked_number)
VALUES (1, 'Карта 1', 'Учебная карта', 200000, 'emerald', '**** **** **** 9883');

INSERT INTO children (id, name, age, initials, age_group, balance_cents)
VALUES ('child-1', 'Миша', 10, 'МП', '7-13', 3000);
