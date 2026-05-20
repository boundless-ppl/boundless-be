package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"boundless-be/errs"
	"boundless-be/model"
)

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

	assignNullString(&item.DocumentID, documentID)
	assignNullString(&item.Notes, notes)
	assignNullString(&item.AIStatus, aiStatus)
	assignNullString(&item.AIMessages, aiMessages)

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
