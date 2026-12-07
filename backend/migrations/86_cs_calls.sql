-- WhatsApp voice calls. AutoMigrate builds cs_calls from
-- internal/models/cs_call.go; this ties it to its number, so deleting a number
-- takes its call history with it the way it takes its threads.

ALTER TABLE cs_calls DROP CONSTRAINT IF EXISTS cs_calls_wa_account_fk;
ALTER TABLE cs_calls ADD CONSTRAINT cs_calls_wa_account_fk
    FOREIGN KEY (wa_account_id) REFERENCES wa_accounts(id) ON DELETE CASCADE;
