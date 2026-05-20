package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func (r *DBDreamTrackerRepository) GetDreamTrackerDashboardSummaryStats(ctx context.Context, userID string) (DreamTrackerDashboardSummaryStats, error) {
	query := `
		WITH tracker_base AS (
			SELECT dt.dream_tracker_id, dt.status, dt.admission_id
			FROM dream_tracker dt
			WHERE dt.user_id = $1
		),
		requirement_counts AS (
			SELECT
				drs.dream_tracker_id,
				COUNT(*)::int AS total_requirements,
				COUNT(*) FILTER (
					WHERE drs.status IN ('UPLOADED', 'VERIFIED', 'VERIFIED_WITH_WARNING')
				)::int AS completed_requirements
			FROM dream_requirement_status drs
			INNER JOIN tracker_base tb ON tb.dream_tracker_id = drs.dream_tracker_id
			GROUP BY drs.dream_tracker_id
		),
		deadline_candidates AS (
			SELECT
				tb.dream_tracker_id,
				m.next_milestone_deadline,
				ap.deadline AS admission_deadline
			FROM tracker_base tb
			LEFT JOIN LATERAL (
				SELECT dkm.deadline_date AS next_milestone_deadline
				FROM dream_key_milestones dkm
				WHERE dkm.dream_tracker_id = tb.dream_tracker_id
				  AND dkm.deadline_date >= NOW() AT TIME ZONE 'UTC'
				ORDER BY dkm.deadline_date ASC
				LIMIT 1
			) m ON TRUE
			LEFT JOIN admission_paths ap ON ap.admission_id = tb.admission_id
		),
		per_tracker AS (
			SELECT
				tb.dream_tracker_id,
				tb.status,
				COALESCE(rc.total_requirements, 0) AS total_requirements,
				COALESCE(rc.completed_requirements, 0) AS completed_requirements,
				COALESCE(dc.next_milestone_deadline, dc.admission_deadline) AS next_deadline
			FROM tracker_base tb
			LEFT JOIN requirement_counts rc ON rc.dream_tracker_id = tb.dream_tracker_id
			LEFT JOIN deadline_candidates dc ON dc.dream_tracker_id = tb.dream_tracker_id
		)
		SELECT
			COUNT(*)::int AS total_trackers,
			COUNT(*) FILTER (
				WHERE status = 'COMPLETED'
				   OR (total_requirements > 0 AND completed_requirements = total_requirements)
			)::int AS completed_trackers,
			COUNT(*) FILTER (
				WHERE status != 'ARCHIVED'
				  AND NOT (
					status = 'COMPLETED'
					OR (total_requirements > 0 AND completed_requirements = total_requirements)
				  )
			)::int AS incomplete_trackers,
			COUNT(*) FILTER (
				WHERE NOT (
					status = 'COMPLETED'
					OR (total_requirements > 0 AND completed_requirements = total_requirements)
				)
				  AND next_deadline IS NOT NULL
				  AND next_deadline >= (NOW() AT TIME ZONE 'UTC')
				  AND next_deadline <= ((NOW() AT TIME ZONE 'UTC') + INTERVAL '7 days')
			)::int AS near_deadline_trackers
		FROM per_tracker
	`

	var stats DreamTrackerDashboardSummaryStats
	if err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&stats.TotalTrackers,
		&stats.CompletedTrackers,
		&stats.IncompleteTrackers,
		&stats.NearDeadlineTrackers,
	); err != nil {
		return DreamTrackerDashboardSummaryStats{}, fmt.Errorf("get dream tracker dashboard summary stats: %w", err)
	}
	return stats, nil
}

func (r *DBDreamTrackerRepository) GetDreamTrackerDashboardSummaryCache(ctx context.Context, userID string) (DreamTrackerDashboardSummaryCache, bool, error) {
	query := `
		SELECT user_id, total_trackers, incomplete_trackers, completed_trackers, near_deadline_trackers, refreshed_at
		FROM dream_tracker_dashboard_summaries
		WHERE user_id = $1
	`

	var cache DreamTrackerDashboardSummaryCache
	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&cache.UserID,
		&cache.TotalTrackers,
		&cache.IncompleteTrackers,
		&cache.CompletedTrackers,
		&cache.NearDeadlineTrackers,
		&cache.RefreshedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DreamTrackerDashboardSummaryCache{}, false, nil
		}
		return DreamTrackerDashboardSummaryCache{}, false, fmt.Errorf("get dream tracker dashboard summary cache: %w", err)
	}
	return cache, true, nil
}

func (r *DBDreamTrackerRepository) UpsertDreamTrackerDashboardSummaryCache(ctx context.Context, cache DreamTrackerDashboardSummaryCache) error {
	query := `
		INSERT INTO dream_tracker_dashboard_summaries
		(user_id, total_trackers, incomplete_trackers, completed_trackers, near_deadline_trackers, refreshed_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE
		SET total_trackers = EXCLUDED.total_trackers,
		    incomplete_trackers = EXCLUDED.incomplete_trackers,
		    completed_trackers = EXCLUDED.completed_trackers,
		    near_deadline_trackers = EXCLUDED.near_deadline_trackers,
		    refreshed_at = EXCLUDED.refreshed_at
	`
	_, err := r.db.ExecContext(
		ctx,
		query,
		cache.UserID,
		cache.TotalTrackers,
		cache.IncompleteTrackers,
		cache.CompletedTrackers,
		cache.NearDeadlineTrackers,
		cache.RefreshedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert dream tracker dashboard summary cache: %w", err)
	}
	return nil
}
