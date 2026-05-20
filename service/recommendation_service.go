package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/monitoring"
	"boundless-be/repository"

	"github.com/google/uuid"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const (
	MaxDocumentSizeBytes                int64 = 5 * 1024 * 1024
	recommendationAllowedCandidateLimit       = 30
)

var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

var allowedDocumentExtensions = map[string]struct{}{
	".pdf":  {},
	".png":  {},
	".jpg":  {},
	".jpeg": {},
}

type UploadInput struct {
	UserID       string
	DocumentType model.DocumentType
	Header       *multipart.FileHeader
}

type StoredObject struct {
	StoragePath string
	PublicURL   string
	SizeBytes   int64
	MIMEType    string
}

type DocumentStorage interface {
	Upload(ctx context.Context, input UploadInput) (StoredObject, error)
}

type UploadDocumentInput struct {
	UserID       string
	DocumentType model.DocumentType
	File         *multipart.FileHeader
}

type UploadDocumentOutput struct {
	Document model.Document
}

type CreateSubmissionInput struct {
	UserID               string
	TranscriptDocumentID *string
	CVDocumentID         *string
	Preferences          []dto.PreferenceInput
}

type CreateSubmissionOutput struct {
	SubmissionID string
	Status       model.RecommendationStatus
	ResultSetID  string
}

type CreateRecommendationWorkflowOutput struct {
	SubmissionID string
	Status       model.RecommendationStatus
	ResultSetID  string
	Result       *dto.GlobalMatchAIRecommendationResponse
}

type RecommendationService struct {
	repo         repository.RecommendationRepository
	storage      DocumentStorage
	aiClient     RecommendationAIClient
	hasAIClient  bool
	documents    recommendationDocumentUseCase
	catalog      recommendationCatalogUseCase
	scholarship  recommendationScholarshipUseCase
	resultMapper recommendationResultMapperUseCase
	jobQueue     chan recommendationAsyncJob
	asyncEnabled bool
}

type recommendationAsyncJob struct {
	submissionID       string
	userID             string
	mode               model.RecommendationMode
	preferences        dto.RecommendationPreferenceInput
	transcriptDocument *string
	cvDocument         *string
	attempt            int
}

func NewRecommendationService(repo repository.RecommendationRepository) *RecommendationService {
	storage := mustBuildDocumentStorage()

	aiURL := strings.TrimSpace(os.Getenv("AI_SERVICE_URL"))
	asyncEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("RECOMMENDATION_ASYNC_ENABLED")), "true")
	service := &RecommendationService{
		repo:         repo,
		storage:      storage,
		asyncEnabled: asyncEnabled,
	}
	if aiURL != "" {
		service.aiClient = NewHTTPRecommendationAIClient(aiURL)
		service.hasAIClient = true
	}
	service.documents = newRecommendationDocumentUseCase(service.repo, service.storage)
	service.catalog = newRecommendationCatalogUseCase(service.repo)
	service.scholarship = newRecommendationScholarshipUseCase(service.repo)
	service.resultMapper = newRecommendationResultMapperUseCase()
	if service.asyncEnabled {
		log.Printf("recommendation async enabled: workers=2 queue_size=64")
		service.startRecommendationWorkers(2)
	}
	return service
}

func NewRecommendationServiceWithDeps(
	repo repository.RecommendationRepository,
	storage DocumentStorage,
	aiClient RecommendationAIClient,
) *RecommendationService {
	service := &RecommendationService{
		repo:         repo,
		storage:      storage,
		aiClient:     aiClient,
		hasAIClient:  aiClient != nil,
		asyncEnabled: false,
	}
	service.documents = newRecommendationDocumentUseCase(service.repo, service.storage)
	service.catalog = newRecommendationCatalogUseCase(service.repo)
	service.scholarship = newRecommendationScholarshipUseCase(service.repo)
	service.resultMapper = newRecommendationResultMapperUseCase()
	return service
}

func (s *RecommendationService) UploadDocument(ctx context.Context, input UploadDocumentInput) (UploadDocumentOutput, error) {
	startedAt := time.Now()
	var createdDoc model.Document
	var resultErr error
	defer func() {
		monitoring.TrackDocumentUpload(
			createdDoc.DocumentID,
			string(input.DocumentType),
			storageProviderName(s.storage),
			createdDoc.MIMEType,
			createdDoc.SizeBytes,
			startedAt,
			resultErr,
		)
	}()

	if input.UserID == "" {
		resultErr = errs.ErrUnauthorized
		return UploadDocumentOutput{}, resultErr
	}
	if input.DocumentType != model.DocumentTypeTranscript && input.DocumentType != model.DocumentTypeCV {
		resultErr = errs.ErrInvalidInput
		return UploadDocumentOutput{}, resultErr
	}
	if err := validateUploadHeader(input.File); err != nil {
		resultErr = err
		return UploadDocumentOutput{}, resultErr
	}

	created, err := s.documents.UploadAndPersist(ctx, input.UserID, input.DocumentType, input.File)
	if err != nil {
		resultErr = err
		return UploadDocumentOutput{}, resultErr
	}
	createdDoc = *created

	return UploadDocumentOutput{Document: *created}, resultErr
}

func (s *RecommendationService) CreateSubmission(ctx context.Context, input CreateSubmissionInput) (CreateSubmissionOutput, error) {
	if input.UserID == "" {
		return CreateSubmissionOutput{}, errs.ErrUnauthorized
	}
	if input.TranscriptDocumentID == nil && input.CVDocumentID == nil {
		return CreateSubmissionOutput{}, errs.ErrNoDocumentProvided
	}

	now := time.Now().UTC()
	submissionID := uuid.NewString()

	var transcriptDoc *model.Document
	if input.TranscriptDocumentID != nil {
		doc, err := s.repo.FindDocumentByIDAndUser(ctx, *input.TranscriptDocumentID, input.UserID)
		if err != nil {
			return CreateSubmissionOutput{}, err
		}
		if doc.DocumentType != model.DocumentTypeTranscript {
			return CreateSubmissionOutput{}, errs.ErrInvalidInput
		}
		transcriptDoc = &doc
	}

	var cvDoc *model.Document
	if input.CVDocumentID != nil {
		doc, err := s.repo.FindDocumentByIDAndUser(ctx, *input.CVDocumentID, input.UserID)
		if err != nil {
			return CreateSubmissionOutput{}, err
		}
		if doc.DocumentType != model.DocumentTypeCV {
			return CreateSubmissionOutput{}, errs.ErrInvalidInput
		}
		cvDoc = &doc
	}

	preferences, err := buildLegacyPreferences(submissionID, now, input.Preferences)
	if err != nil {
		return CreateSubmissionOutput{}, err
	}

	submission := model.RecommendationSubmission{
		RecSubmissionID:      submissionID,
		UserID:               input.UserID,
		Status:               model.RecommendationStatusDraft,
		CreatedAt:            now,
		UpdatedAt:            now,
		TranscriptDocumentID: documentIDPtr(transcriptDoc),
		CVDocumentID:         documentIDPtr(cvDoc),
	}

	if _, err := s.repo.CreateSubmission(ctx, repository.CreateSubmissionParams{
		Submission:  submission,
		Preferences: preferences,
	}); err != nil {
		return CreateSubmissionOutput{}, err
	}

	return CreateSubmissionOutput{
		SubmissionID: submissionID,
		Status:       model.RecommendationStatusDraft,
	}, nil
}

func (s *RecommendationService) CreateProfileRecommendation(
	ctx context.Context,
	userID string,
	req dto.CreateProfileRecommendationRequest,
) (CreateRecommendationWorkflowOutput, error) {
	if req.TranscriptFile == nil || req.CVFile == nil {
		return CreateRecommendationWorkflowOutput{}, errs.ErrInvalidInput
	}

	return s.processRecommendation(
		ctx,
		userID,
		model.RecommendationModeProfile,
		&documentUploadRequest{documentType: model.DocumentTypeTranscript, header: req.TranscriptFile},
		&documentUploadRequest{documentType: model.DocumentTypeCV, header: req.CVFile},
		req.RecommendationPreferenceInput,
	)
}

func (s *RecommendationService) CreateTranscriptRecommendation(
	ctx context.Context,
	userID string,
	req dto.CreateTranscriptRecommendationRequest,
) (CreateRecommendationWorkflowOutput, error) {
	if req.TranscriptFile == nil && req.TranscriptDocumentID == nil {
		return CreateRecommendationWorkflowOutput{}, errs.ErrInvalidInput
	}

	if req.TranscriptDocumentID != nil {
		reused, err := s.reuseTranscriptRecommendation(ctx, userID, *req.TranscriptDocumentID, req.RecommendationPreferenceInput)
		if err == nil {
			return reused, nil
		}
		if !errors.Is(err, errs.ErrSubmissionNotFound) && !errors.Is(err, errs.ErrDocumentNotFound) {
			return CreateRecommendationWorkflowOutput{}, err
		}
		if req.TranscriptFile == nil {
			if errors.Is(err, errs.ErrDocumentNotFound) {
				return CreateRecommendationWorkflowOutput{}, err
			}
			return CreateRecommendationWorkflowOutput{}, errs.ErrExternalService
		}
	}

	return s.processRecommendation(
		ctx,
		userID,
		model.RecommendationModeTranscript,
		&documentUploadRequest{documentType: model.DocumentTypeTranscript, header: req.TranscriptFile},
		nil,
		req.RecommendationPreferenceInput,
	)
}

func (s *RecommendationService) CreateCVRecommendation(
	ctx context.Context,
	userID string,
	req dto.CreateCVRecommendationRequest,
) (CreateRecommendationWorkflowOutput, error) {
	if req.CVFile == nil {
		return CreateRecommendationWorkflowOutput{}, errs.ErrInvalidInput
	}

	return s.processRecommendation(
		ctx,
		userID,
		model.RecommendationModeCV,
		nil,
		&documentUploadRequest{documentType: model.DocumentTypeCV, header: req.CVFile},
		req.RecommendationPreferenceInput,
	)
}

func (s *RecommendationService) GetSubmissionDetail(ctx context.Context, userID, submissionID string) (repository.SubmissionDetail, error) {
	if userID == "" {
		return repository.SubmissionDetail{}, errs.ErrUnauthorized
	}
	return s.repo.FindSubmissionDetail(ctx, submissionID, userID)
}

type documentUploadRequest struct {
	documentType model.DocumentType
	header       *multipart.FileHeader
}

type preparedRecommendationSubmission struct {
	submissionID         string
	userID               string
	mode                 model.RecommendationMode
	preferences          dto.RecommendationPreferenceInput
	transcriptDocumentID *string
	cvDocumentID         *string
	transcriptUpload     *documentUploadRequest
	cvUpload             *documentUploadRequest
}

func (s *RecommendationService) processRecommendation(
	ctx context.Context,
	userID string,
	mode model.RecommendationMode,
	transcriptReq *documentUploadRequest,
	cvReq *documentUploadRequest,
	preferences dto.RecommendationPreferenceInput,
) (CreateRecommendationWorkflowOutput, error) {
	if userID == "" {
		return CreateRecommendationWorkflowOutput{}, errs.ErrUnauthorized
	}
	if !s.hasAIClient {
		return CreateRecommendationWorkflowOutput{}, errs.ErrExternalService
	}

	prepared, err := s.prepareRecommendationSubmission(ctx, userID, mode, transcriptReq, cvReq, preferences)
	if err != nil {
		return CreateRecommendationWorkflowOutput{}, err
	}
	if s.asyncEnabled {
		if err := s.enqueueRecommendationJob(prepared); err != nil {
			_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
			return CreateRecommendationWorkflowOutput{}, err
		}
		log.Printf("recommendation job accepted: submission_id=%s mode=%s user_id=%s", prepared.submissionID, prepared.mode, prepared.userID)
		return CreateRecommendationWorkflowOutput{
			SubmissionID: prepared.submissionID,
			Status:       model.RecommendationStatusProcessing,
		}, nil
	}
	return s.executeRecommendationPipeline(ctx, prepared)
}

func (s *RecommendationService) prepareRecommendationSubmission(
	ctx context.Context,
	userID string,
	mode model.RecommendationMode,
	transcriptReq *documentUploadRequest,
	cvReq *documentUploadRequest,
	preferences dto.RecommendationPreferenceInput,
) (preparedRecommendationSubmission, error) {
	now := time.Now().UTC()
	submissionID := uuid.NewString()
	submittedAt := now

	var transcriptDoc *model.Document
	var cvDoc *model.Document
	var err error

	if transcriptReq != nil {
		transcriptDoc, err = s.documents.UploadAndPersist(ctx, userID, transcriptReq.documentType, transcriptReq.header)
		if err != nil {
			return preparedRecommendationSubmission{}, err
		}
	}
	if cvReq != nil {
		cvDoc, err = s.documents.UploadAndPersist(ctx, userID, cvReq.documentType, cvReq.header)
		if err != nil {
			return preparedRecommendationSubmission{}, err
		}
	}

	legacyPrefs := flattenStructuredPreferences(submissionID, now, preferences)
	submission := model.RecommendationSubmission{
		RecSubmissionID:      submissionID,
		UserID:               userID,
		Mode:                 mode,
		TranscriptDocumentID: documentIDPtr(transcriptDoc),
		CVDocumentID:         documentIDPtr(cvDoc),
		Status:               model.RecommendationStatusProcessing,
		CreatedAt:            now,
		SubmittedAt:          &submittedAt,
		UpdatedAt:            now,
	}
	if _, err := s.repo.CreateSubmission(ctx, repository.CreateSubmissionParams{
		Submission:  submission,
		Preferences: legacyPrefs,
	}); err != nil {
		return preparedRecommendationSubmission{}, err
	}

	return preparedRecommendationSubmission{
		submissionID:         submissionID,
		userID:               userID,
		mode:                 mode,
		preferences:          preferences,
		transcriptDocumentID: documentIDPtr(transcriptDoc),
		cvDocumentID:         documentIDPtr(cvDoc),
		transcriptUpload:     transcriptReq,
		cvUpload:             cvReq,
	}, nil
}

func (s *RecommendationService) executeRecommendationPipeline(
	ctx context.Context,
	prepared preparedRecommendationSubmission,
) (CreateRecommendationWorkflowOutput, error) {
	log.Printf("recommendation pipeline start: submission_id=%s mode=%s user_id=%s async=%t", prepared.submissionID, prepared.mode, prepared.userID, s.asyncEnabled)
	startedAt := time.Now()
	var resultCount int
	var resultErr error
	defer func() {
		monitoring.TrackRecommendationRequest(
			string(prepared.mode),
			prepared.submissionID,
			"global-match-ai",
			resultCount,
			0,
			startedAt,
			resultErr,
		)
	}()

	stageStartedAt := time.Now()
	allowedCandidates, err := s.catalog.BuildAllowedCandidates(ctx, prepared.preferences)
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=build_allowed_candidates duration_ms=%d allowed_candidates=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
		len(allowedCandidates),
	)
	if err != nil {
		_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
		resultErr = err
		return CreateRecommendationWorkflowOutput{}, resultErr
	}

	transcriptReq := prepared.transcriptUpload
	cvReq := prepared.cvUpload
	if s.asyncEnabled {
		stageStartedAt = time.Now()
		transcriptReq, cvReq, err = s.documents.BuildUploadRequestsFromStoredDocuments(ctx, prepared.submissionID, prepared.userID, prepared.transcriptDocumentID, prepared.cvDocumentID)
		log.Printf(
			"recommendation pipeline stage: submission_id=%s mode=%s stage=build_upload_requests duration_ms=%d",
			prepared.submissionID,
			prepared.mode,
			time.Since(stageStartedAt).Milliseconds(),
		)
		if err != nil {
			_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
			resultErr = err
			return CreateRecommendationWorkflowOutput{}, resultErr
		}
	}

	stageStartedAt = time.Now()
	aiResponse, err := s.callRecommendationAI(ctx, prepared.mode, transcriptReq, cvReq, prepared.preferences, allowedCandidates)
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=call_ai duration_ms=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
	)
	if err != nil {
		_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
		resultErr = fmt.Errorf("%w: %v", errs.ErrExternalService, err)
		return CreateRecommendationWorkflowOutput{}, resultErr
	}

	stageStartedAt = time.Now()
	filteredResponse, err := s.catalog.FilterRecommendationsToCatalog(ctx, aiResponse, prepared.preferences)
	if err != nil {
		_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
		resultErr = err
		return CreateRecommendationWorkflowOutput{}, resultErr
	}
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=filter_to_catalog duration_ms=%d top_recommendations=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
		len(filteredResponse.TopRecommendations),
	)

	stageStartedAt = time.Now()
	filteredResponse, err = s.scholarship.Enrich(ctx, filteredResponse)
	if err != nil {
		_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
		resultErr = err
		return CreateRecommendationWorkflowOutput{}, resultErr
	}
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=enrich_scholarship duration_ms=%d top_recommendations=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
		len(filteredResponse.TopRecommendations),
	)

	now := time.Now().UTC()
	resultSetID := uuid.NewString()
	stageStartedAt = time.Now()
	resultRows, err := s.resultMapper.Map(resultSetID, now, filteredResponse)
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=map_results duration_ms=%d result_rows=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
		len(resultRows),
	)
	if err != nil {
		_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
		resultErr = fmt.Errorf("map AI result: %w", err)
		return CreateRecommendationWorkflowOutput{}, resultErr
	}
	resultCount = len(resultRows)

	if len(resultRows) > 0 {
		stageStartedAt = time.Now()
		if _, err := s.repo.CreateResultSet(ctx, prepared.submissionID, now, resultRows); err != nil {
			_ = s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusFailed)
			resultErr = err
			return CreateRecommendationWorkflowOutput{}, resultErr
		}
		log.Printf(
			"recommendation pipeline stage: submission_id=%s mode=%s stage=save_result_set duration_ms=%d result_rows=%d",
			prepared.submissionID,
			prepared.mode,
			time.Since(stageStartedAt).Milliseconds(),
			len(resultRows),
		)
	}

	stageStartedAt = time.Now()
	if err := s.repo.UpdateSubmissionStatus(ctx, prepared.submissionID, prepared.userID, model.RecommendationStatusCompleted); err != nil {
		resultErr = err
		return CreateRecommendationWorkflowOutput{}, resultErr
	}
	log.Printf(
		"recommendation pipeline stage: submission_id=%s mode=%s stage=mark_completed duration_ms=%d",
		prepared.submissionID,
		prepared.mode,
		time.Since(stageStartedAt).Milliseconds(),
	)
	log.Printf("recommendation pipeline completed: submission_id=%s mode=%s result_count=%d duration_ms=%d", prepared.submissionID, prepared.mode, resultCount, time.Since(startedAt).Milliseconds())

	return CreateRecommendationWorkflowOutput{
		SubmissionID: prepared.submissionID,
		Status:       model.RecommendationStatusCompleted,
		ResultSetID:  resultSetID,
		Result:       filteredResponse,
	}, nil
}

func (s *RecommendationService) callRecommendationAI(
	ctx context.Context,
	mode model.RecommendationMode,
	transcriptReq *documentUploadRequest,
	cvReq *documentUploadRequest,
	preferences dto.RecommendationPreferenceInput,
	allowedCandidates []dto.AIAllowedCandidate,
) (*dto.GlobalMatchAIRecommendationResponse, error) {
	callStartedAt := time.Now()
	var depErr error
	defer func() {
		monitoring.TrackExternalDependencyCall("ai_api", "recommendation", "global-match-ai", 0, callStartedAt, depErr)
	}()

	switch mode {
	case model.RecommendationModeProfile:
		resp, err := s.aiClient.RecommendProfile(ctx, dto.AIProfileRecommendationRequest{
			TranscriptFile:    transcriptReq.header,
			CVFile:            cvReq.header,
			Preferences:       preferences,
			AllowedCandidates: allowedCandidates,
		})
		if err != nil {
			depErr = err
			return nil, err
		}
		return &resp, nil
	case model.RecommendationModeTranscript:
		resp, err := s.aiClient.RecommendTranscript(ctx, dto.AITranscriptRecommendationRequest{
			TranscriptFile:    transcriptReq.header,
			Preferences:       preferences,
			AllowedCandidates: allowedCandidates,
		})
		if err != nil {
			depErr = err
			return nil, err
		}
		return &resp, nil
	case model.RecommendationModeCV:
		resp, err := s.aiClient.RecommendCV(ctx, dto.AICVRecommendationRequest{
			CVFile:            cvReq.header,
			Preferences:       preferences,
			AllowedCandidates: allowedCandidates,
		})
		if err != nil {
			depErr = err
			return nil, err
		}
		return &resp, nil
	default:
		depErr = errs.ErrInvalidInput
		return nil, depErr
	}
}

func (s *RecommendationService) reuseTranscriptRecommendation(
	ctx context.Context,
	userID string,
	documentID string,
	preferences dto.RecommendationPreferenceInput,
) (CreateRecommendationWorkflowOutput, error) {
	if userID == "" {
		return CreateRecommendationWorkflowOutput{}, errs.ErrUnauthorized
	}

	doc, err := s.repo.FindDocumentByIDAndUser(ctx, documentID, userID)
	if err != nil {
		return CreateRecommendationWorkflowOutput{}, err
	}
	if doc.DocumentType != model.DocumentTypeTranscript {
		return CreateRecommendationWorkflowOutput{}, errs.ErrInvalidInput
	}

	detail, err := s.repo.FindLatestCompletedSubmissionByTranscriptDocument(ctx, userID, documentID)
	if err != nil {
		return CreateRecommendationWorkflowOutput{}, err
	}

	requestPrefs := flattenStructuredPreferences("compare", time.Time{}, preferences)
	if !sameRecommendationPreferences(detail.Preferences, requestPrefs) {
		return CreateRecommendationWorkflowOutput{}, errs.ErrSubmissionNotFound
	}
	if detail.LatestResultSet == nil {
		return CreateRecommendationWorkflowOutput{}, errs.ErrSubmissionNotFound
	}

	return CreateRecommendationWorkflowOutput{
		SubmissionID: detail.Submission.RecSubmissionID,
		Status:       detail.Submission.Status,
		ResultSetID:  detail.LatestResultSet.ResultSetID,
		Result:       submissionDetailToAIResponse(detail),
	}, nil
}

func sameRecommendationPreferences(existing []model.RecommendationPreference, requested []model.RecommendationPreference) bool {
	if len(existing) != len(requested) {
		return false
	}

	counts := make(map[string]int, len(existing))
	for _, pref := range existing {
		key := pref.PreferenceKey + "\x00" + pref.PreferenceValue
		counts[key]++
	}
	for _, pref := range requested {
		key := pref.PreferenceKey + "\x00" + pref.PreferenceValue
		counts[key]--
		if counts[key] < 0 {
			return false
		}
	}
	for _, count := range counts {
		if count != 0 {
			return false
		}
	}
	return true
}

func submissionDetailToAIResponse(detail repository.SubmissionDetail) *dto.GlobalMatchAIRecommendationResponse {
	if detail.LatestResultSet == nil {
		return nil
	}

	topRecommendations := make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(detail.Results))
	for _, row := range detail.Results {
		pros := make([]string, 0)
		cons := make([]string, 0)
		preferenceReasoning := make([]string, 0)
		matchEvidence := make([]string, 0)
		scholarships := make([]dto.GlobalMatchAIScholarshipRecommendationResponse, 0)

		if err := json.Unmarshal([]byte(row.ProsJSON), &pros); err != nil {
			pros = []string{}
		}
		if err := json.Unmarshal([]byte(row.ConsJSON), &cons); err != nil {
			cons = []string{}
		}
		if row.PreferenceReasoningJSON != "" {
			if err := json.Unmarshal([]byte(row.PreferenceReasoningJSON), &preferenceReasoning); err != nil {
				preferenceReasoning = []string{}
			}
		}
		if row.MatchEvidenceJSON != "" {
			if err := json.Unmarshal([]byte(row.MatchEvidenceJSON), &matchEvidence); err != nil {
				matchEvidence = []string{}
			}
		}
		if row.ScholarshipRecommendationsJSON != "" {
			if err := json.Unmarshal([]byte(row.ScholarshipRecommendationsJSON), &scholarships); err != nil {
				scholarships = []dto.GlobalMatchAIScholarshipRecommendationResponse{}
			}
		}
		if len(preferenceReasoning) == 0 && row.ReasonSummary != "" {
			preferenceReasoning = []string{row.ReasonSummary}
		}
		if len(matchEvidence) == 0 && row.ReasonSummary != "" {
			matchEvidence = []string{row.ReasonSummary}
		}

		topRecommendations = append(topRecommendations, dto.GlobalMatchAITopRecommendationResponse{
			Rank:                       row.RankNo,
			ProgramID:                  row.ProgramID,
			UniversityName:             row.UniversityName,
			ProgramName:                row.ProgramName,
			Country:                    row.Country,
			FitScore:                   row.FitScore,
			AdmissionChanceScore:       row.AdmissionChanceScore,
			OverallRecommendationScore: row.OverallRecommendationScore,
			FitLevel:                   row.FitLevel,
			AdmissionDifficulty:        row.AdmissionDifficulty,
			Overview:                   row.Overview,
			WhyThisUniversity:          row.WhyThisUniversity,
			WhyThisProgram:             row.WhyThisProgram,
			PreferenceReasoning:        preferenceReasoning,
			MatchEvidence:              matchEvidence,
			ScholarshipRecommendations: scholarships,
			Pros:                       pros,
			Cons:                       cons,
		})
	}

	return &dto.GlobalMatchAIRecommendationResponse{
		TopRecommendations: topRecommendations,
	}
}

func prioritizeRecommendations(
	recommendations []dto.GlobalMatchAITopRecommendationResponse,
	preferredCountries []string,
) []dto.GlobalMatchAITopRecommendationResponse {
	if len(recommendations) <= 1 {
		return recommendations
	}

	preferredCountrySet := make(map[string]struct{}, len(preferredCountries))
	for _, country := range preferredCountries {
		normalized := normalizeRecommendationCatalogValue(country)
		if normalized == "" {
			continue
		}
		preferredCountrySet[normalized] = struct{}{}
	}
	if len(preferredCountrySet) == 0 {
		return recommendations
	}

	preferred := make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(recommendations))
	others := make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(recommendations))
	for _, item := range recommendations {
		if _, ok := preferredCountrySet[normalizeRecommendationCatalogValue(item.Country)]; ok {
			preferred = append(preferred, item)
			continue
		}
		others = append(others, item)
	}

	switch len(preferred) {
	case 0:
		return recommendations
	case 1:
		ordered := make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(recommendations))
		ordered = append(ordered, preferred[0])
		ordered = append(ordered, others...)
		return ordered
	default:
		ordered := make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(recommendations))
		ordered = append(ordered, preferred...)
		ordered = append(ordered, others...)
		return ordered
	}
}

func normalizeRecommendationCatalogValue(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(strings.ToLower(value))), " ")
}

func optionalStringPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func (s *RecommendationService) startRecommendationWorkers(workerCount int) {
	if workerCount < 1 {
		workerCount = 1
	}
	queueSize := 64
	s.jobQueue = make(chan recommendationAsyncJob, queueSize)
	for i := 0; i < workerCount; i++ {
		go s.runRecommendationWorker()
	}
}

func (s *RecommendationService) enqueueRecommendationJob(prepared preparedRecommendationSubmission) error {
	if s.jobQueue == nil {
		return errs.ErrExternalService
	}
	job := recommendationAsyncJob{
		submissionID:       prepared.submissionID,
		userID:             prepared.userID,
		mode:               prepared.mode,
		preferences:        prepared.preferences,
		transcriptDocument: prepared.transcriptDocumentID,
		cvDocument:         prepared.cvDocumentID,
		attempt:            0,
	}

	select {
	case s.jobQueue <- job:
		log.Printf("recommendation job queued: submission_id=%s mode=%s attempt=%d", job.submissionID, job.mode, job.attempt+1)
		return nil
	default:
		log.Printf("recommendation job queue full: submission_id=%s mode=%s", job.submissionID, job.mode)
		return errs.ErrExternalService
	}
}

func (s *RecommendationService) runRecommendationWorker() {
	for job := range s.jobQueue {
		log.Printf("recommendation worker picked job: submission_id=%s mode=%s attempt=%d", job.submissionID, job.mode, job.attempt+1)
		prepared := preparedRecommendationSubmission{
			submissionID:         job.submissionID,
			userID:               job.userID,
			mode:                 job.mode,
			preferences:          job.preferences,
			transcriptDocumentID: job.transcriptDocument,
			cvDocumentID:         job.cvDocument,
		}
		if _, err := s.executeRecommendationPipeline(context.Background(), prepared); err != nil {
			log.Printf("recommendation worker job failed: submission_id=%s mode=%s attempt=%d err=%v", job.submissionID, job.mode, job.attempt+1, err)
			if job.attempt < 2 {
				job.attempt++
				time.Sleep(time.Duration(job.attempt) * time.Second)
				select {
				case s.jobQueue <- job:
					log.Printf("recommendation worker requeued job: submission_id=%s mode=%s next_attempt=%d", job.submissionID, job.mode, job.attempt+1)
				default:
					log.Printf("recommendation worker dropped retry (queue full): submission_id=%s mode=%s", job.submissionID, job.mode)
				}
			}
			continue
		}
		log.Printf("recommendation worker job done: submission_id=%s mode=%s", job.submissionID, job.mode)
	}
}

func matchPreferredCountryCodes(preferredCountries []string, countryCodes []string) []string {
	if len(preferredCountries) == 0 || len(countryCodes) == 0 {
		return nil
	}

	preferred := make(map[string]struct{}, len(preferredCountries))
	for _, country := range preferredCountries {
		normalized := normalizeRecommendationCatalogValue(country)
		if normalized == "" {
			continue
		}
		preferred[normalized] = struct{}{}
	}
	if len(preferred) == 0 {
		return nil
	}

	matchedCodes := make([]string, 0, len(countryCodes))
	for _, code := range countryCodes {
		normalizedCode := normalizeRecommendationCatalogValue(code)
		normalizedName := normalizeRecommendationCatalogValue(countryCodeDisplayName(code))
		if _, ok := preferred[normalizedCode]; ok {
			matchedCodes = append(matchedCodes, code)
			continue
		}
		if _, ok := preferred[normalizedName]; ok {
			matchedCodes = append(matchedCodes, code)
		}
	}

	return matchedCodes
}

func countryCodeDisplayName(code string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return ""
	}
	region, err := language.ParseRegion(trimmed)
	if err != nil {
		return trimmed
	}
	name := display.English.Regions().Name(region)
	if strings.TrimSpace(name) == "" {
		return strings.ToUpper(trimmed)
	}
	return name
}

func buildLegacyPreferences(submissionID string, now time.Time, preferences []dto.PreferenceInput) ([]model.RecommendationPreference, error) {
	result := make([]model.RecommendationPreference, 0, len(preferences))
	for _, pref := range preferences {
		if strings.TrimSpace(pref.Key) == "" || strings.TrimSpace(pref.Value) == "" {
			return nil, errs.ErrInvalidInput
		}
		result = append(result, model.RecommendationPreference{
			PrefID:          uuid.NewString(),
			RecSubmissionID: submissionID,
			PreferenceKey:   pref.Key,
			PreferenceValue: pref.Value,
			CreatedAt:       now,
		})
	}
	return result, nil
}

func flattenStructuredPreferences(
	submissionID string,
	now time.Time,
	preferences dto.RecommendationPreferenceInput,
) []model.RecommendationPreference {
	result := make([]model.RecommendationPreference, 0, 16)
	addStringSlicePreference(&result, submissionID, now, "continents", preferences.Continents)
	addStringSlicePreference(&result, submissionID, now, "countries", preferences.Countries)
	addStringSlicePreference(&result, submissionID, now, "fields_of_study", preferences.FieldsOfStudy)
	addStringPreference(&result, submissionID, now, "degree_level", preferences.DegreeLevel)
	addStringSlicePreference(&result, submissionID, now, "languages", preferences.Languages)
	addStringSlicePreference(&result, submissionID, now, "budget_preferences", preferences.BudgetPreferences)
	addStringSlicePreference(&result, submissionID, now, "scholarship_types", preferences.ScholarshipTypes)
	addStringSlicePreference(&result, submissionID, now, "start_periods", preferences.StartPeriods)
	addStringPreference(&result, submissionID, now, "additional_preference", preferences.AdditionalPreference)
	return result
}

func addStringSlicePreference(target *[]model.RecommendationPreference, submissionID string, now time.Time, key string, values []string) {
	for _, value := range values {
		addStringPreference(target, submissionID, now, key, value)
	}
}

func addStringPreference(target *[]model.RecommendationPreference, submissionID string, now time.Time, key, value string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return
	}
	*target = append(*target, model.RecommendationPreference{
		PrefID:          uuid.NewString(),
		RecSubmissionID: submissionID,
		PreferenceKey:   key,
		PreferenceValue: trimmed,
		CreatedAt:       now,
	})
}

func documentIDPtr(doc *model.Document) *string {
	if doc == nil {
		return nil
	}
	return &doc.DocumentID
}

func validateUploadHeader(header *multipart.FileHeader) error {
	if header == nil {
		return errs.ErrInvalidInput
	}
	if header.Size <= 0 || header.Size > MaxDocumentSizeBytes {
		return errs.ErrInvalidInput
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if _, ok := allowedDocumentExtensions[ext]; !ok {
		return errs.ErrInvalidInput
	}

	return nil
}

func detectContentType(data []byte) string {
	contentType := http.DetectContentType(data)
	if contentType == "" {
		return "application/octet-stream"
	}
	return contentType
}
