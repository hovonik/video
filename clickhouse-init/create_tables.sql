CREATE TABLE IF NOT EXISTS video_history
(
    user_id UInt32,
    video_id UInt32,
    watched_seconds UInt16,
    timestamp DateTime,
    event_type String DEFAULT 'view'
)
ENGINE = MergeTree()
ORDER BY (user_id, timestamp);