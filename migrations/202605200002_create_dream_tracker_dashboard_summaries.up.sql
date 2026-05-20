CREATE TABLE IF NOT EXISTS dream_tracker_dashboard_summaries (
  user_id TEXT PRIMARY KEY REFERENCES users(user_id) ON DELETE CASCADE,
  total_trackers INTEGER NOT NULL DEFAULT 0,
  incomplete_trackers INTEGER NOT NULL DEFAULT 0,
  completed_trackers INTEGER NOT NULL DEFAULT 0,
  near_deadline_trackers INTEGER NOT NULL DEFAULT 0,
  refreshed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_dream_tracker_dashboard_summaries_refreshed_at
  ON dream_tracker_dashboard_summaries (refreshed_at);
