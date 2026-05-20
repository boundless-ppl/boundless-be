package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"boundless-be/errs"
	"boundless-be/model"

	"github.com/google/uuid"
)

type DreamTrackerDetail struct {
	DreamTracker model.DreamTracker
	Summary      model.DreamTrackerSummary
	ProgramInfo  model.DreamTrackerProgramInfo
	Requirements []model.DreamRequirementDetail
	Milestones   []model.DreamKeyMilestone
	Fundings     []model.DreamTrackerFundingOption
}

type DreamTrackerSeed struct {
	ProgramID   string
	Title       string
	AdmissionID *string
	FundingID   *string
}

type DreamTrackerDashboardSummaryStats struct {
	TotalTrackers        int
	IncompleteTrackers   int
	CompletedTrackers    int
	NearDeadlineTrackers int
}

type DreamTrackerDashboardSummaryCache struct {
	UserID               string
	TotalTrackers        int
	IncompleteTrackers   int
	CompletedTrackers    int
	NearDeadlineTrackers int
	RefreshedAt          time.Time
}

type DreamTrackerRepository interface {
	CreateDreamTracker(ctx context.Context, tracker model.DreamTracker) (model.DreamTracker, error)
	FindDreamTrackersByUser(ctx context.Context, userID string) ([]model.DreamTracker, error)
	FindDreamTrackerDetailsByUser(ctx context.Context, userID string) ([]DreamTrackerDetail, error)
	FindDreamTrackerDetail(ctx context.Context, dreamTrackerID, userID string) (DreamTrackerDetail, error)
	GetDreamTrackerDashboardSummaryStats(ctx context.Context, userID string) (DreamTrackerDashboardSummaryStats, error)
	GetDreamTrackerDashboardSummaryCache(ctx context.Context, userID string) (DreamTrackerDashboardSummaryCache, bool, error)
	UpsertDreamTrackerDashboardSummaryCache(ctx context.Context, cache DreamTrackerDashboardSummaryCache) error
	ResolveDreamTrackerSeed(ctx context.Context, programID *string, sourceRecResultID *string, scholarshipName *string) (DreamTrackerSeed, error)
	CreateDocument(ctx context.Context, doc model.Document) (model.Document, error)
	FindDocumentByIDAndUser(ctx context.Context, documentID, userID string) (model.Document, error)
	FindReusableDocumentByUserAndType(ctx context.Context, userID, documentType string) (model.Document, bool, error)
	FindDreamRequirementStatusByIDAndUser(ctx context.Context, dreamReqStatusID, userID string) (model.DreamRequirementStatus, error)
	UpdateDreamRequirementStatus(ctx context.Context, requirement model.DreamRequirementStatus) error
	FindFundingNamesByIDs(ctx context.Context, fundingIDs []string) (map[string]string, error)
}

type DBDreamTrackerRepository struct {
	db *sql.DB
}

func NewDreamTrackerRepository(db *sql.DB) *DBDreamTrackerRepository {
	return &DBDreamTrackerRepository{db: db}
}

func (r *DBDreamTrackerRepository) CreateDreamTracker(ctx context.Context, tracker model.DreamTracker) (model.DreamTracker, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return model.DreamTracker{}, fmt.Errorf("begin tx create dream tracker: %w", err)
	}
	defer tx.Rollback()

	insertTrackerQuery := `
		INSERT INTO dream_tracker
		(dream_tracker_id, user_id, program_id, admission_id, funding_id, title, status, created_at, updated_at, source_type, req_submission_id, source_rec_result_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`
	_, err = tx.ExecContext(
		ctx,
		insertTrackerQuery,
		tracker.DreamTrackerID,
		tracker.UserID,
		tracker.ProgramID,
		nullString(tracker.AdmissionID),
		nullString(tracker.FundingID),
		tracker.Title,
		tracker.Status,
		tracker.CreatedAt,
		tracker.UpdatedAt,
		tracker.SourceType,
		nullString(tracker.ReqSubmissionID),
		nullString(tracker.SourceRecResultID),
	)
	if err != nil {
		return model.DreamTracker{}, fmt.Errorf("insert dream tracker: %w", err)
	}

	if err := r.seedDreamRequirementStatuses(ctx, tx, tracker); err != nil {
		return model.DreamTracker{}, err
	}

	if err := tx.Commit(); err != nil {
		return model.DreamTracker{}, fmt.Errorf("commit create dream tracker: %w", err)
	}

	return tracker, nil
}

func (r *DBDreamTrackerRepository) FindDreamTrackerDetail(ctx context.Context, dreamTrackerID, userID string) (DreamTrackerDetail, error) {
	startedAt := time.Now()
	var detail DreamTrackerDetail
	stageStartedAt := time.Now()
	tracker, err := r.findDreamTracker(ctx, dreamTrackerID, userID)
	if err != nil {
		log.Printf("dream tracker repo detail failed: user_id=%s dream_tracker_id=%s stage=find_tracker duration_ms=%d err=%v", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds(), err)
		return DreamTrackerDetail{}, err
	}
	log.Printf("dream tracker repo detail stage: user_id=%s dream_tracker_id=%s stage=find_tracker duration_ms=%d", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds())

	// Treat enrichment queries as best-effort so one inconsistent related row
	// does not break the entire dream tracker dashboard for the user.
	stageStartedAt = time.Now()
	requirements, err := r.findDreamRequirementDetails(ctx, dreamTrackerID)
	if err != nil {
		requirements = []model.DreamRequirementDetail{}
	}
	log.Printf("dream tracker repo detail stage: user_id=%s dream_tracker_id=%s stage=find_requirements duration_ms=%d requirements=%d", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds(), len(requirements))
	stageStartedAt = time.Now()
	programInfo, err := r.findDreamTrackerProgramInfo(ctx, tracker)
	if err != nil {
		programInfo = model.DreamTrackerProgramInfo{ProgramID: tracker.ProgramID}
	}
	log.Printf("dream tracker repo detail stage: user_id=%s dream_tracker_id=%s stage=find_program_info duration_ms=%d", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds())
	stageStartedAt = time.Now()
	milestones, err := r.findDreamKeyMilestones(ctx, dreamTrackerID)
	if err != nil {
		milestones = []model.DreamKeyMilestone{}
	}
	log.Printf("dream tracker repo detail stage: user_id=%s dream_tracker_id=%s stage=find_milestones duration_ms=%d milestones=%d", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds(), len(milestones))
	stageStartedAt = time.Now()
	fundings, err := r.findDreamTrackerFundings(ctx, tracker)
	if err != nil {
		fundings = []model.DreamTrackerFundingOption{}
	}
	log.Printf("dream tracker repo detail stage: user_id=%s dream_tracker_id=%s stage=find_fundings duration_ms=%d fundings=%d", userID, dreamTrackerID, time.Since(stageStartedAt).Milliseconds(), len(fundings))
	detail.DreamTracker = tracker
	detail.ProgramInfo = programInfo
	detail.Requirements = requirements
	detail.Milestones = milestones
	detail.Fundings = fundings
	log.Printf("dream tracker repo detail completed: user_id=%s dream_tracker_id=%s duration_ms=%d", userID, dreamTrackerID, time.Since(startedAt).Milliseconds())
	return detail, nil
}

func (r *DBDreamTrackerRepository) FindDreamTrackersByUser(ctx context.Context, userID string) ([]model.DreamTracker, error) {
	query := `
		SELECT dream_tracker_id, user_id, program_id, admission_id, funding_id, title, status, created_at, updated_at, source_type, req_submission_id, source_rec_result_id
		FROM dream_tracker
		WHERE user_id = $1
		ORDER BY updated_at DESC, created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("find dream trackers by user: %w", err)
	}
	defer rows.Close()

	items := make([]model.DreamTracker, 0)
	for rows.Next() {
		item, scanErr := scanDreamTracker(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dream trackers by user: %w", err)
	}

	return items, nil
}

func (r *DBDreamTrackerRepository) FindDreamTrackerDetailsByUser(ctx context.Context, userID string) ([]DreamTrackerDetail, error) {
	trackers, err := r.FindDreamTrackersByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(trackers) == 0 {
		return []DreamTrackerDetail{}, nil
	}

	trackerIDs := make([]string, 0, len(trackers))
	detailByID := make(map[string]*DreamTrackerDetail, len(trackers))
	for _, tracker := range trackers {
		trackerIDs = append(trackerIDs, tracker.DreamTrackerID)
		detailByID[tracker.DreamTrackerID] = &DreamTrackerDetail{
			DreamTracker: tracker,
			ProgramInfo:  model.DreamTrackerProgramInfo{ProgramID: tracker.ProgramID},
			Requirements: []model.DreamRequirementDetail{},
			Milestones:   []model.DreamKeyMilestone{},
			Fundings:     []model.DreamTrackerFundingOption{},
		}
	}

	trackerIDsJSON, err := json.Marshal(trackerIDs)
	if err != nil {
		return nil, fmt.Errorf("marshal dream tracker ids: %w", err)
	}

	reqQuery := `
		SELECT drs.dream_req_status_id, drs.dream_tracker_id, drs.document_id, drs.req_catalog_id, drs.status, drs.notes, drs.ai_status, drs.ai_messages, drs.created_at,
		       rc.key, rc.label, rc.kategori, rc.deskripsi, COALESCE(fr.is_required, FALSE),
		       d.original_filename, d.public_url, d.mime_type, d.size_bytes, d.document_type, d.uploaded_at
		FROM dream_requirement_status drs
		INNER JOIN dream_tracker dt ON dt.dream_tracker_id = drs.dream_tracker_id
		INNER JOIN requirement_catalog rc ON rc.req_catalog_id = drs.req_catalog_id
		LEFT JOIN funding_requirements fr ON fr.funding_id = dt.funding_id AND fr.req_catalog_id = drs.req_catalog_id
		LEFT JOIN documents d ON d.document_id = drs.document_id
		WHERE drs.dream_tracker_id::text IN (
			SELECT value FROM jsonb_array_elements_text($1::jsonb)
		)
		ORDER BY drs.created_at ASC, drs.dream_req_status_id ASC
	`
	if rows, qErr := r.db.QueryContext(ctx, reqQuery, string(trackerIDsJSON)); qErr == nil {
		defer rows.Close()
		for rows.Next() {
			item, scanErr := scanDreamRequirementDetail(rows)
			if scanErr != nil {
				log.Printf("dream tracker bulk detail scan requirement failed: user_id=%s err=%v", userID, scanErr)
				continue
			}
			if detail := detailByID[item.DreamTrackerID]; detail != nil {
				detail.Requirements = append(detail.Requirements, item)
			}
		}
	} else {
		log.Printf("dream tracker bulk detail requirements failed: user_id=%s err=%v", userID, qErr)
	}

	programQuery := `
		SELECT
			dt.dream_tracker_id,
			ap.nama,
			ap.intake,
			ap.deadline,
			ap.website_url,
			COALESCE(NULLIF(rr.program_name, ''), p.nama),
			COALESCE(NULLIF(rr.university_name, ''), u.nama)
		FROM dream_tracker dt
		LEFT JOIN admission_paths ap ON ap.admission_id = dt.admission_id
		LEFT JOIN recommendation_results rr ON rr.rec_result_id = dt.source_rec_result_id
		LEFT JOIN programs p ON p.program_id = dt.program_id
		LEFT JOIN universities u ON u.id = p.university_id
		WHERE dt.dream_tracker_id::text IN (
			SELECT value FROM jsonb_array_elements_text($1::jsonb)
		)
	`
	if rows, qErr := r.db.QueryContext(ctx, programQuery, string(trackerIDsJSON)); qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var dreamTrackerID string
			var admissionName sql.NullString
			var intake sql.NullString
			var admissionDeadline sql.NullTime
			var admissionURL sql.NullString
			var programName sql.NullString
			var universityName sql.NullString
			if scanErr := rows.Scan(
				&dreamTrackerID,
				&admissionName,
				&intake,
				&admissionDeadline,
				&admissionURL,
				&programName,
				&universityName,
			); scanErr != nil {
				log.Printf("dream tracker bulk detail scan program failed: user_id=%s err=%v", userID, scanErr)
				continue
			}
			if detail := detailByID[dreamTrackerID]; detail != nil {
				assignNullString(&detail.ProgramInfo.AdmissionName, admissionName)
				assignNullString(&detail.ProgramInfo.Intake, intake)
				assignNullTime(&detail.ProgramInfo.AdmissionDeadline, admissionDeadline)
				assignNullString(&detail.ProgramInfo.AdmissionURL, admissionURL)
				assignNullString(&detail.ProgramInfo.ProgramName, programName)
				assignNullString(&detail.ProgramInfo.UniversityName, universityName)
			}
		}
	} else {
		log.Printf("dream tracker bulk detail program info failed: user_id=%s err=%v", userID, qErr)
	}

	milestoneQuery := `
		SELECT dream_milestone_id, dream_tracker_id, title, description, deadline_date, is_required, status, created_at, updated_at
		FROM dream_key_milestones
		WHERE dream_tracker_id::text IN (
			SELECT value FROM jsonb_array_elements_text($1::jsonb)
		)
		ORDER BY deadline_date ASC NULLS LAST, created_at ASC
	`
	if rows, qErr := r.db.QueryContext(ctx, milestoneQuery, string(trackerIDsJSON)); qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var item model.DreamKeyMilestone
			var description sql.NullString
			var deadlineDate sql.NullTime
			if scanErr := rows.Scan(
				&item.DreamMilestoneID,
				&item.DreamTrackerID,
				&item.Title,
				&description,
				&deadlineDate,
				&item.IsRequired,
				&item.Status,
				&item.CreatedAt,
				&item.UpdatedAt,
			); scanErr != nil {
				log.Printf("dream tracker bulk detail scan milestone failed: user_id=%s err=%v", userID, scanErr)
				continue
			}
			assignNullString(&item.Description, description)
			assignNullTime(&item.DeadlineDate, deadlineDate)
			if detail := detailByID[item.DreamTrackerID]; detail != nil {
				detail.Milestones = append(detail.Milestones, item)
			}
		}
	} else {
		log.Printf("dream tracker bulk detail milestones failed: user_id=%s err=%v", userID, qErr)
	}

	fundingQuery := `
		SELECT tb.dream_tracker_id, tb.funding_id, fo.funding_id, fo.nama_beasiswa, fo.deskripsi, fo.provider, fo.tipe_pembiayaan, fo.website
		FROM dream_tracker tb
		INNER JOIN admission_funding af ON af.admission_id = tb.admission_id
		INNER JOIN funding_options fo ON fo.funding_id = af.funding_id
		WHERE tb.dream_tracker_id::text IN (
			SELECT value FROM jsonb_array_elements_text($1::jsonb)
		)
		ORDER BY tb.dream_tracker_id ASC, fo.nama_beasiswa ASC
	`
	if rows, qErr := r.db.QueryContext(ctx, fundingQuery, string(trackerIDsJSON)); qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var dreamTrackerID string
			var selectedFundingID sql.NullString
			var item model.DreamTrackerFundingOption
			if scanErr := rows.Scan(
				&dreamTrackerID,
				&selectedFundingID,
				&item.FundingID,
				&item.NamaBeasiswa,
				&item.Deskripsi,
				&item.Provider,
				&item.TipePembiayaan,
				&item.Website,
			); scanErr != nil {
				log.Printf("dream tracker bulk detail scan funding failed: user_id=%s err=%v", userID, scanErr)
				continue
			}
			if selectedFundingID.Valid {
				item.Status = fundingStatusForTracker(item.FundingID, &selectedFundingID.String)
			} else {
				item.Status = model.DreamTrackerFundingStatusAvailable
			}
			if detail := detailByID[dreamTrackerID]; detail != nil {
				detail.Fundings = append(detail.Fundings, item)
			}
		}
	} else {
		log.Printf("dream tracker bulk detail fundings failed: user_id=%s err=%v", userID, qErr)
	}

	missingFundingIDs := make(map[string]struct{})
	for _, tracker := range trackers {
		if tracker.FundingID == nil || strings.TrimSpace(*tracker.FundingID) == "" {
			continue
		}
		selected := strings.TrimSpace(*tracker.FundingID)
		detail := detailByID[tracker.DreamTrackerID]
		found := false
		for _, item := range detail.Fundings {
			if strings.TrimSpace(item.FundingID) == selected {
				found = true
				break
			}
		}
		if !found {
			missingFundingIDs[selected] = struct{}{}
		}
	}

	if len(missingFundingIDs) > 0 {
		missingIDs := make([]string, 0, len(missingFundingIDs))
		for id := range missingFundingIDs {
			missingIDs = append(missingIDs, id)
		}
		missingIDsJSON, mErr := json.Marshal(missingIDs)
		if mErr == nil {
			query := `
				SELECT fo.funding_id, fo.nama_beasiswa, fo.deskripsi, fo.provider, fo.tipe_pembiayaan, fo.website
				FROM funding_options fo
				WHERE fo.funding_id IN (
					SELECT value FROM jsonb_array_elements_text($1::jsonb)
				)
			`
			if rows, qErr := r.db.QueryContext(ctx, query, string(missingIDsJSON)); qErr == nil {
				defer rows.Close()
				fundingByID := make(map[string]model.DreamTrackerFundingOption, len(missingIDs))
				for rows.Next() {
					var item model.DreamTrackerFundingOption
					if scanErr := rows.Scan(&item.FundingID, &item.NamaBeasiswa, &item.Deskripsi, &item.Provider, &item.TipePembiayaan, &item.Website); scanErr != nil {
						continue
					}
					item.Status = model.DreamTrackerFundingStatusSelected
					fundingByID[item.FundingID] = item
				}
				for _, tracker := range trackers {
					if tracker.FundingID == nil || strings.TrimSpace(*tracker.FundingID) == "" {
						continue
					}
					selected := strings.TrimSpace(*tracker.FundingID)
					detail := detailByID[tracker.DreamTrackerID]
					found := false
					for _, item := range detail.Fundings {
						if strings.TrimSpace(item.FundingID) == selected {
							found = true
							break
						}
					}
					if !found {
						if item, ok := fundingByID[selected]; ok {
							detail.Fundings = append(detail.Fundings, item)
						}
					}
				}
			}
		}
	}

	items := make([]DreamTrackerDetail, 0, len(trackers))
	for _, tracker := range trackers {
		if detail := detailByID[tracker.DreamTrackerID]; detail != nil {
			items = append(items, *detail)
		}
	}
	return items, nil
}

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

func (r *DBDreamTrackerRepository) FindFundingNamesByIDs(ctx context.Context, fundingIDs []string) (map[string]string, error) {
	names := make(map[string]string)
	if len(fundingIDs) == 0 {
		return names, nil
	}

	unique := make(map[string]struct{}, len(fundingIDs))
	filtered := make([]string, 0, len(fundingIDs))
	for _, id := range fundingIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, exists := unique[trimmed]; exists {
			continue
		}
		unique[trimmed] = struct{}{}
		filtered = append(filtered, trimmed)
	}
	if len(filtered) == 0 {
		return names, nil
	}

	payload, err := json.Marshal(filtered)
	if err != nil {
		return nil, fmt.Errorf("marshal funding ids: %w", err)
	}

	query := `
		SELECT funding_id, nama_beasiswa
		FROM funding_options
		WHERE funding_id::text IN (
			SELECT value FROM jsonb_array_elements_text($1::jsonb)
		)
	`
	rows, err := r.db.QueryContext(ctx, query, string(payload))
	if err != nil {
		return nil, fmt.Errorf("find funding names by ids: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id string
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan funding name: %w", err)
		}
		if strings.TrimSpace(id) == "" {
			continue
		}
		if name.Valid && strings.TrimSpace(name.String) != "" {
			names[id] = strings.TrimSpace(name.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate funding names: %w", err)
	}

	return names, nil
}

func (r *DBDreamTrackerRepository) ResolveDreamTrackerSeed(ctx context.Context, programID *string, sourceRecResultID *string, scholarshipName *string) (DreamTrackerSeed, error) {
	if programID == nil && sourceRecResultID == nil {
		return DreamTrackerSeed{}, errs.ErrInvalidInput
	}

	query := `
		WITH base AS (
			SELECT
				COALESCE(NULLIF(rr.program_id, ''), $1) AS program_id,
				COALESCE(NULLIF(rr.program_name, ''), p.nama) AS program_name,
				COALESCE(NULLIF(rr.university_name, ''), u.nama) AS university_name
			FROM programs p
			JOIN universities u ON u.id = p.university_id
			LEFT JOIN recommendation_results rr ON rr.rec_result_id = $2
			WHERE p.program_id = COALESCE(NULLIF(rr.program_id, ''), $1)
			LIMIT 1
		)
		SELECT
			base.program_id,
			COALESCE(NULLIF(base.program_name, ''), NULLIF(base.university_name, ''), base.program_id) AS title,
			COALESCE(sm.admission_id, ap.admission_id),
			COALESCE(sm.funding_id, af.funding_id)
		FROM base
		LEFT JOIN LATERAL (
			SELECT ap.admission_id, af.funding_id
			FROM admission_paths ap
			INNER JOIN admission_funding af ON af.admission_id = ap.admission_id
			INNER JOIN funding_options fo ON fo.funding_id = af.funding_id
			WHERE $3 IS NOT NULL
			  AND ap.program_id = base.program_id
			  AND LOWER(BTRIM(fo.nama_beasiswa)) = LOWER(BTRIM($3))
			ORDER BY ap.deadline ASC NULLS LAST, ap.admission_id ASC, af.admission_funding_id ASC
			LIMIT 1
		) sm ON TRUE
		LEFT JOIN LATERAL (
			SELECT ap.admission_id
			FROM admission_paths ap
			WHERE ap.program_id = base.program_id
			ORDER BY ap.deadline ASC NULLS LAST, ap.admission_id ASC
			LIMIT 1
		) ap ON sm.admission_id IS NULL
		LEFT JOIN LATERAL (
			SELECT af.funding_id
			FROM admission_funding af
			INNER JOIN funding_options fo ON fo.funding_id = af.funding_id
			WHERE ap.admission_id IS NOT NULL AND af.admission_id = ap.admission_id
			ORDER BY
				CASE fo.tipe_pembiayaan
					WHEN 'SCHOLARSHIP' THEN 0
					WHEN 'ASSISTANTSHIP' THEN 1
					WHEN 'SPONSORSHIP' THEN 2
					WHEN 'LOAN' THEN 3
					ELSE 4
				END,
				fo.nama_beasiswa ASC,
				af.admission_funding_id ASC
			LIMIT 1
		) af ON TRUE
	`

	var seed DreamTrackerSeed
	var admissionID sql.NullString
	var fundingID sql.NullString
	err := r.db.QueryRowContext(
		ctx,
		query,
		nullString(programID),
		nullString(sourceRecResultID),
		nullString(scholarshipName),
	).Scan(&seed.ProgramID, &seed.Title, &admissionID, &fundingID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DreamTrackerSeed{}, errs.ErrInvalidInput
		}
		return DreamTrackerSeed{}, fmt.Errorf("resolve dream tracker seed: %w", err)
	}
	assignNullString(&seed.AdmissionID, admissionID)
	assignNullString(&seed.FundingID, fundingID)
	return seed, nil
}

func (r *DBDreamTrackerRepository) CreateDocument(ctx context.Context, doc model.Document) (model.Document, error) {
	query := `
		INSERT INTO documents
		(document_id, user_id, original_filename, storage_path, public_url, mime_type, size_bytes, document_type, uploaded_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`
	_, err := r.db.ExecContext(
		ctx,
		query,
		doc.DocumentID,
		doc.UserID,
		doc.OriginalFilename,
		doc.StoragePath,
		doc.PublicURL,
		doc.MIMEType,
		doc.SizeBytes,
		doc.DocumentType,
		doc.UploadedAt,
	)
	if err != nil {
		return model.Document{}, fmt.Errorf("insert document: %w", err)
	}
	return doc, nil
}

func (r *DBDreamTrackerRepository) FindDocumentByIDAndUser(ctx context.Context, documentID, userID string) (model.Document, error) {
	query := `
		SELECT document_id, user_id, nama, original_filename, storage_path, dokumen_url, public_url, mime_type, size_bytes, dokumen_size_kb, document_type, uploaded_at
		FROM documents
		WHERE document_id = $1 AND user_id = $2
	`

	var doc model.Document
	var nama sql.NullString
	var originalFilename sql.NullString
	var storagePath sql.NullString
	var dokumenURL sql.NullString
	var publicURL sql.NullString
	var sizeBytes sql.NullInt64
	var dokumenSizeKB sql.NullInt64
	var documentType sql.NullString

	err := r.db.QueryRowContext(ctx, query, documentID, userID).Scan(
		&doc.DocumentID,
		&doc.UserID,
		&nama,
		&originalFilename,
		&storagePath,
		&dokumenURL,
		&publicURL,
		&doc.MIMEType,
		&sizeBytes,
		&dokumenSizeKB,
		&documentType,
		&doc.UploadedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Document{}, errs.ErrDocumentNotFound
		}
		return model.Document{}, fmt.Errorf("find document by id and user: %w", err)
	}

	if nama.Valid {
		doc.Nama = nama.String
	}
	if originalFilename.Valid {
		doc.OriginalFilename = originalFilename.String
	}
	if storagePath.Valid {
		doc.StoragePath = storagePath.String
	}
	if dokumenURL.Valid {
		doc.DokumenURL = dokumenURL.String
	}
	if publicURL.Valid {
		doc.PublicURL = publicURL.String
	}
	if sizeBytes.Valid {
		doc.SizeBytes = sizeBytes.Int64
	}
	if dokumenSizeKB.Valid {
		doc.DokumenSizeKB = dokumenSizeKB.Int64
	}
	if documentType.Valid {
		doc.DocumentType = model.DocumentType(documentType.String)
	}

	return doc, nil
}

func (r *DBDreamTrackerRepository) FindReusableDocumentByUserAndType(ctx context.Context, userID, documentType string) (model.Document, bool, error) {
	query := `
		SELECT d.document_id, d.user_id, d.original_filename, d.storage_path, d.public_url, d.mime_type, d.size_bytes, d.document_type, d.uploaded_at
		FROM documents d
		INNER JOIN dream_requirement_status drs ON drs.document_id = d.document_id
		INNER JOIN dream_tracker dt ON dt.dream_tracker_id = drs.dream_tracker_id
		WHERE d.user_id = $1
		  AND UPPER(d.document_type) = UPPER($2)
		  AND dt.user_id = $1
		  AND drs.status IN ('VERIFIED', 'VERIFIED_WITH_WARNING', 'REUSED')
		ORDER BY d.uploaded_at DESC
		LIMIT 1
	`
	var doc model.Document
	err := r.db.QueryRowContext(ctx, query, userID, documentType).Scan(
		&doc.DocumentID,
		&doc.UserID,
		&doc.OriginalFilename,
		&doc.StoragePath,
		&doc.PublicURL,
		&doc.MIMEType,
		&doc.SizeBytes,
		&doc.DocumentType,
		&doc.UploadedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Document{}, false, nil
		}
		return model.Document{}, false, fmt.Errorf("find reusable document by user and type: %w", err)
	}
	return doc, true, nil
}

func (r *DBDreamTrackerRepository) FindDreamRequirementStatusByIDAndUser(ctx context.Context, dreamReqStatusID, userID string) (model.DreamRequirementStatus, error) {
	query := `
		SELECT drs.dream_req_status_id, drs.dream_tracker_id, drs.document_id, drs.req_catalog_id, drs.status, drs.notes, drs.ai_status, drs.ai_messages, drs.created_at
		FROM dream_requirement_status drs
		INNER JOIN dream_tracker dt ON dt.dream_tracker_id = drs.dream_tracker_id
		WHERE drs.dream_req_status_id = $1 AND dt.user_id = $2
	`

	var item model.DreamRequirementStatus
	var documentID sql.NullString
	var notes sql.NullString
	var aiStatus sql.NullString
	var aiMessages sql.NullString

	err := r.db.QueryRowContext(ctx, query, dreamReqStatusID, userID).Scan(
		&item.DreamReqStatusID,
		&item.DreamTrackerID,
		&documentID,
		&item.ReqCatalogID,
		&item.Status,
		&notes,
		&aiStatus,
		&aiMessages,
		&item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.DreamRequirementStatus{}, errs.ErrDreamRequirementNotFound
		}
		return model.DreamRequirementStatus{}, fmt.Errorf("find dream requirement status: %w", err)
	}

	if documentID.Valid {
		item.DocumentID = &documentID.String
	}
	if notes.Valid {
		item.Notes = &notes.String
	}
	if aiStatus.Valid {
		item.AIStatus = &aiStatus.String
	}
	if aiMessages.Valid {
		item.AIMessages = &aiMessages.String
	}

	return item, nil
}

func (r *DBDreamTrackerRepository) UpdateDreamRequirementStatus(ctx context.Context, requirement model.DreamRequirementStatus) error {
	query := `
		UPDATE dream_requirement_status
		SET document_id = $2, status = $3, notes = $4, ai_status = $5, ai_messages = $6
		WHERE dream_req_status_id = $1
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		requirement.DreamReqStatusID,
		nullString(requirement.DocumentID),
		requirement.Status,
		nullString(requirement.Notes),
		nullString(requirement.AIStatus),
		nullString(requirement.AIMessages),
	)
	if err != nil {
		return fmt.Errorf("update dream requirement status: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows update dream requirement status: %w", err)
	}
	if affected == 0 {
		return errs.ErrDreamRequirementNotFound
	}

	return nil
}

func (r *DBDreamTrackerRepository) seedDreamRequirementStatuses(ctx context.Context, tx *sql.Tx, tracker model.DreamTracker) error {
	if tracker.FundingID == nil {
		return nil
	}

	reqCatalogIDs, err := findFundingRequirementIDs(ctx, tx, *tracker.FundingID)
	if err != nil {
		return err
	}

	for _, reqCatalogID := range reqCatalogIDs {
		if err := insertDreamRequirementStatus(ctx, tx, tracker, reqCatalogID); err != nil {
			return err
		}
	}
	return nil
}

func findFundingRequirementIDs(ctx context.Context, tx *sql.Tx, fundingID string) ([]string, error) {
	reqQuery := `
		SELECT req_catalog_id
		FROM funding_requirements
		WHERE funding_id = $1
		ORDER BY sort_order ASC, funding_req_id ASC
	`
	rows, err := tx.QueryContext(ctx, reqQuery, fundingID)
	if err != nil {
		return nil, fmt.Errorf("find funding requirements: %w", err)
	}
	defer rows.Close()

	reqCatalogIDs := make([]string, 0)
	for rows.Next() {
		var reqCatalogID string
		if err := rows.Scan(&reqCatalogID); err != nil {
			return nil, fmt.Errorf("scan funding requirement: %w", err)
		}
		reqCatalogIDs = append(reqCatalogIDs, reqCatalogID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate funding requirements: %w", err)
	}
	return reqCatalogIDs, nil
}

func insertDreamRequirementStatus(ctx context.Context, tx *sql.Tx, tracker model.DreamTracker, reqCatalogID string) error {
	insertRequirementQuery := `
		INSERT INTO dream_requirement_status
		(dream_req_status_id, dream_tracker_id, document_id, req_catalog_id, status, notes, ai_status, ai_messages, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`
	_, err := tx.ExecContext(
		ctx,
		insertRequirementQuery,
		uuid.NewString(),
		tracker.DreamTrackerID,
		nil,
		reqCatalogID,
		model.DreamRequirementStatusNotUploaded,
		nil,
		nil,
		nil,
		tracker.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert dream requirement status: %w", err)
	}
	return nil
}

func (r *DBDreamTrackerRepository) findDreamTracker(ctx context.Context, dreamTrackerID, userID string) (model.DreamTracker, error) {
	query := `
		SELECT dream_tracker_id, user_id, program_id, admission_id, funding_id, title, status, created_at, updated_at, source_type, req_submission_id, source_rec_result_id
		FROM dream_tracker
		WHERE dream_tracker_id = $1 AND user_id = $2
	`

	tracker, err := scanDreamTrackerRow(r.db.QueryRowContext(ctx, query, dreamTrackerID, userID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.DreamTracker{}, errs.ErrDreamTrackerNotFound
		}
		return model.DreamTracker{}, fmt.Errorf("find dream tracker detail: %w", err)
	}

	return tracker, nil
}

func scanDreamTracker(scanner interface {
	Scan(dest ...any) error
}) (model.DreamTracker, error) {
	item, err := scanDreamTrackerRow(scanner)
	if err != nil {
		return model.DreamTracker{}, fmt.Errorf("scan dream tracker: %w", err)
	}
	return item, nil
}

func scanDreamTrackerRow(scanner interface {
	Scan(dest ...any) error
}) (model.DreamTracker, error) {
	var tracker model.DreamTracker
	var admissionID sql.NullString
	var fundingID sql.NullString
	var reqSubmissionID sql.NullString
	var sourceRecResultID sql.NullString

	err := scanner.Scan(
		&tracker.DreamTrackerID,
		&tracker.UserID,
		&tracker.ProgramID,
		&admissionID,
		&fundingID,
		&tracker.Title,
		&tracker.Status,
		&tracker.CreatedAt,
		&tracker.UpdatedAt,
		&tracker.SourceType,
		&reqSubmissionID,
		&sourceRecResultID,
	)
	if err != nil {
		return model.DreamTracker{}, err
	}

	assignNullString(&tracker.AdmissionID, admissionID)
	assignNullString(&tracker.FundingID, fundingID)
	assignNullString(&tracker.ReqSubmissionID, reqSubmissionID)
	assignNullString(&tracker.SourceRecResultID, sourceRecResultID)

	return tracker, nil
}

func (r *DBDreamTrackerRepository) findDreamRequirementDetails(ctx context.Context, dreamTrackerID string) ([]model.DreamRequirementDetail, error) {
	reqQuery := `
		SELECT drs.dream_req_status_id, drs.dream_tracker_id, drs.document_id, drs.req_catalog_id, drs.status, drs.notes, drs.ai_status, drs.ai_messages, drs.created_at,
		       rc.key, rc.label, rc.kategori, rc.deskripsi, COALESCE(fr.is_required, FALSE),
		       d.original_filename, d.public_url, d.mime_type, d.size_bytes, d.document_type, d.uploaded_at
		FROM dream_requirement_status drs
		INNER JOIN dream_tracker dt ON dt.dream_tracker_id = drs.dream_tracker_id
		INNER JOIN requirement_catalog rc ON rc.req_catalog_id = drs.req_catalog_id
		LEFT JOIN funding_requirements fr ON fr.funding_id = dt.funding_id AND fr.req_catalog_id = drs.req_catalog_id
		LEFT JOIN documents d ON d.document_id = drs.document_id
		WHERE drs.dream_tracker_id = $1
		ORDER BY drs.created_at ASC, drs.dream_req_status_id ASC
	`
	rows, err := r.db.QueryContext(ctx, reqQuery, dreamTrackerID)
	if err != nil {
		return nil, fmt.Errorf("find dream requirement details: %w", err)
	}
	defer rows.Close()

	items := make([]model.DreamRequirementDetail, 0)
	for rows.Next() {
		item, err := scanDreamRequirementDetail(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dream requirement details: %w", err)
	}
	return items, nil
}

func scanDreamRequirementDetail(scanner interface {
	Scan(dest ...any) error
}) (model.DreamRequirementDetail, error) {
	var item model.DreamRequirementDetail
	var documentID sql.NullString
	var notes sql.NullString
	var aiStatus sql.NullString
	var aiMessages sql.NullString
	var requirementDescription sql.NullString
	var originalFilename sql.NullString
	var publicURL sql.NullString
	var mimeType sql.NullString
	var sizeBytes sql.NullInt64
	var documentType sql.NullString
	var uploadedAt sql.NullTime

	if err := scanner.Scan(
		&item.DreamRequirementStatus.DreamReqStatusID,
		&item.DreamRequirementStatus.DreamTrackerID,
		&documentID,
		&item.DreamRequirementStatus.ReqCatalogID,
		&item.DreamRequirementStatus.Status,
		&notes,
		&aiStatus,
		&aiMessages,
		&item.DreamRequirementStatus.CreatedAt,
		&item.RequirementKey,
		&item.RequirementLabel,
		&item.RequirementCategory,
		&requirementDescription,
		&item.IsRequired,
		&originalFilename,
		&publicURL,
		&mimeType,
		&sizeBytes,
		&documentType,
		&uploadedAt,
	); err != nil {
		return model.DreamRequirementDetail{}, fmt.Errorf("scan dream requirement detail: %w", err)
	}

	assignNullString(&item.DreamRequirementStatus.DocumentID, documentID)
	assignNullString(&item.DreamRequirementStatus.Notes, notes)
	assignNullString(&item.DreamRequirementStatus.AIStatus, aiStatus)
	assignNullString(&item.DreamRequirementStatus.AIMessages, aiMessages)
	assignNullString(&item.RequirementDescription, requirementDescription)
	item.ActionLabel, item.CanUpload, item.NeedsReupload = buildRequirementAction(item.DreamRequirementStatus.Status)
	if item.DocumentID != nil {
		item.Document = &model.Document{
			DocumentID: *item.DocumentID,
		}
		if originalFilename.Valid {
			item.Document.OriginalFilename = originalFilename.String
		}
		if publicURL.Valid {
			item.Document.PublicURL = publicURL.String
		}
		if mimeType.Valid {
			item.Document.MIMEType = mimeType.String
		}
		if sizeBytes.Valid {
			item.Document.SizeBytes = sizeBytes.Int64
		}
		if documentType.Valid {
			item.Document.DocumentType = model.DocumentType(documentType.String)
		}
		if uploadedAt.Valid {
			item.Document.UploadedAt = uploadedAt.Time
		}
	}

	return item, nil
}

func (r *DBDreamTrackerRepository) findDreamTrackerProgramInfo(ctx context.Context, tracker model.DreamTracker) (model.DreamTrackerProgramInfo, error) {
	info := model.DreamTrackerProgramInfo{ProgramID: tracker.ProgramID}

	query := `
		SELECT
			ap.nama,
			ap.intake,
			ap.deadline,
			ap.website_url,
			COALESCE(NULLIF(rr.program_name, ''), p.nama),
			COALESCE(NULLIF(rr.university_name, ''), u.nama)
		FROM dream_tracker dt
		LEFT JOIN admission_paths ap ON ap.admission_id = dt.admission_id
		LEFT JOIN recommendation_results rr ON rr.rec_result_id = dt.source_rec_result_id
		LEFT JOIN programs p ON p.program_id = dt.program_id
		LEFT JOIN universities u ON u.id = p.university_id
		WHERE dt.dream_tracker_id = $1
	`

	var admissionName sql.NullString
	var intake sql.NullString
	var admissionDeadline sql.NullTime
	var admissionURL sql.NullString
	var programName sql.NullString
	var universityName sql.NullString

	err := r.db.QueryRowContext(ctx, query, tracker.DreamTrackerID).Scan(
		&admissionName,
		&intake,
		&admissionDeadline,
		&admissionURL,
		&programName,
		&universityName,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return info, nil
		}
		return model.DreamTrackerProgramInfo{}, fmt.Errorf("find dream tracker program info: %w", err)
	}

	assignNullString(&info.AdmissionName, admissionName)
	assignNullString(&info.Intake, intake)
	assignNullTime(&info.AdmissionDeadline, admissionDeadline)
	assignNullString(&info.AdmissionURL, admissionURL)
	assignNullString(&info.ProgramName, programName)
	assignNullString(&info.UniversityName, universityName)
	return info, nil
}

func (r *DBDreamTrackerRepository) findDreamKeyMilestones(ctx context.Context, dreamTrackerID string) ([]model.DreamKeyMilestone, error) {
	query := `
		SELECT dream_milestone_id, dream_tracker_id, title, description, deadline_date, is_required, status, created_at, updated_at
		FROM dream_key_milestones
		WHERE dream_tracker_id = $1
		ORDER BY deadline_date ASC NULLS LAST, created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, dreamTrackerID)
	if err != nil {
		return nil, fmt.Errorf("find dream key milestones: %w", err)
	}
	defer rows.Close()

	items := make([]model.DreamKeyMilestone, 0)
	for rows.Next() {
		var item model.DreamKeyMilestone
		var description sql.NullString
		var deadlineDate sql.NullTime
		if err := rows.Scan(
			&item.DreamMilestoneID,
			&item.DreamTrackerID,
			&item.Title,
			&description,
			&deadlineDate,
			&item.IsRequired,
			&item.Status,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan dream key milestone: %w", err)
		}
		assignNullString(&item.Description, description)
		assignNullTime(&item.DeadlineDate, deadlineDate)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dream key milestones: %w", err)
	}
	return items, nil
}

func (r *DBDreamTrackerRepository) findDreamTrackerFundings(ctx context.Context, tracker model.DreamTracker) ([]model.DreamTrackerFundingOption, error) {
	if tracker.AdmissionID == nil && tracker.FundingID == nil {
		return []model.DreamTrackerFundingOption{}, nil
	}

	if tracker.AdmissionID == nil {
		return r.findSelectedFundingOnly(ctx, tracker)
	}

	query := `
		SELECT fo.funding_id, fo.nama_beasiswa, fo.deskripsi, fo.provider, fo.tipe_pembiayaan, fo.website
		FROM admission_funding af
		INNER JOIN funding_options fo ON fo.funding_id = af.funding_id
		WHERE af.admission_id = $1
		ORDER BY fo.nama_beasiswa ASC
	`
	rows, err := r.db.QueryContext(ctx, query, *tracker.AdmissionID)
	if err != nil {
		return nil, fmt.Errorf("find dream tracker fundings: %w", err)
	}
	defer rows.Close()

	items := make([]model.DreamTrackerFundingOption, 0)
	for rows.Next() {
		item, err := scanDreamTrackerFunding(rows)
		if err != nil {
			return nil, err
		}
		item.Status = fundingStatusForTracker(item.FundingID, tracker.FundingID)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dream tracker fundings: %w", err)
	}
	items, err = r.appendMissingSelectedFunding(ctx, items, tracker.FundingID)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *DBDreamTrackerRepository) findSelectedFundingOnly(ctx context.Context, tracker model.DreamTracker) ([]model.DreamTrackerFundingOption, error) {
	if tracker.FundingID == nil {
		return []model.DreamTrackerFundingOption{}, nil
	}

	selectedFunding, err := r.findFundingByID(ctx, *tracker.FundingID)
	if err != nil {
		return nil, err
	}
	selectedFunding.Status = model.DreamTrackerFundingStatusSelected
	return []model.DreamTrackerFundingOption{selectedFunding}, nil
}

func (r *DBDreamTrackerRepository) appendMissingSelectedFunding(
	ctx context.Context,
	items []model.DreamTrackerFundingOption,
	fundingID *string,
) ([]model.DreamTrackerFundingOption, error) {
	if len(items) > 0 || fundingID == nil {
		return items, nil
	}

	selectedFunding, err := r.findFundingByID(ctx, *fundingID)
	if err != nil {
		return nil, err
	}
	selectedFunding.Status = model.DreamTrackerFundingStatusSelected
	return append(items, selectedFunding), nil
}

func fundingStatusForTracker(fundingID string, selectedFundingID *string) model.DreamTrackerFundingStatus {
	if selectedFundingID != nil && fundingID == *selectedFundingID {
		return model.DreamTrackerFundingStatusSelected
	}
	return model.DreamTrackerFundingStatusAvailable
}

func (r *DBDreamTrackerRepository) findFundingByID(ctx context.Context, fundingID string) (model.DreamTrackerFundingOption, error) {
	query := `
		SELECT funding_id, nama_beasiswa, deskripsi, provider, tipe_pembiayaan, website
		FROM funding_options
		WHERE funding_id = $1
	`
	row, err := r.db.QueryContext(ctx, query, fundingID)
	if err != nil {
		return model.DreamTrackerFundingOption{}, fmt.Errorf("find funding by id: %w", err)
	}
	defer row.Close()
	if !row.Next() {
		if err := row.Err(); err != nil {
			return model.DreamTrackerFundingOption{}, fmt.Errorf("find funding by id: %w", err)
		}
		return model.DreamTrackerFundingOption{}, nil
	}
	return scanDreamTrackerFunding(row)
}

func scanDreamTrackerFunding(scanner interface {
	Scan(dest ...any) error
}) (model.DreamTrackerFundingOption, error) {
	var item model.DreamTrackerFundingOption
	var description sql.NullString
	if err := scanner.Scan(
		&item.FundingID,
		&item.NamaBeasiswa,
		&description,
		&item.Provider,
		&item.TipePembiayaan,
		&item.Website,
	); err != nil {
		return model.DreamTrackerFundingOption{}, fmt.Errorf("scan dream tracker funding: %w", err)
	}
	assignNullString(&item.Deskripsi, description)
	return item, nil
}

func assignNullTime(target **time.Time, value sql.NullTime) {
	if value.Valid {
		timeValue := value.Time
		*target = &timeValue
	}
}

func buildRequirementAction(status model.DreamRequirementStatusValue) (string, bool, bool) {
	switch status {
	case model.DreamRequirementStatusRejected, model.DreamRequirementStatusNeedsReview:
		return "Upload Ulang", true, true
	case model.DreamRequirementStatusUploaded, model.DreamRequirementStatusReviewing:
		return "Upload Ulang", true, false
	case model.DreamRequirementStatusNotUploaded:
		return "Upload", true, false
	default:
		return "", false, false
	}
}

func assignNullString(target **string, value sql.NullString) {
	if value.Valid {
		*target = &value.String
	}
}
