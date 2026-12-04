-- PostgreSQL only. Each actor has at most one current model configuration.
CREATE TABLE np_model_settings (
    actor_id text PRIMARY KEY,
    version uuid NOT NULL,
    ciphertext bytea NOT NULL
);
COMMENT ON COLUMN np_model_settings.ciphertext IS 'AES-256-GCM with random nonce, authenticated against actor_id and version';
