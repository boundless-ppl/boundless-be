package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"boundless-be/errs"
	"boundless-be/model"
)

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
