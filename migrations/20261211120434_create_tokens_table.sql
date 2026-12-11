-- +goose Up
CREATE TABLE tokens (
    token_hash BINARY(32) NOT NULL,
    username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    expires_at DATETIME(6) NOT NULL,

    PRIMARY KEY (token_hash),
    CONSTRAINT fk_tokens_account
        FOREIGN KEY (username) REFERENCES accounts(username) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE tokens;
