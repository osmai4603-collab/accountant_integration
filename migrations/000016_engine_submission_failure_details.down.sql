ALTER TABLE engine_submissions
    DROP COLUMN IF EXISTS failure_message,
    DROP COLUMN IF EXISTS failure_code;
