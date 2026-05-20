package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"boundless-be/dto"
	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/repository"

	"github.com/google/uuid"
)

type recommendationDocumentUseCase interface {
	UploadAndPersist(ctx context.Context, userID string, documentType model.DocumentType, header *multipart.FileHeader) (*model.Document, error)
	BuildUploadRequestsFromStoredDocuments(ctx context.Context, submissionID string, userID string, transcriptDocumentID *string, cvDocumentID *string) (*documentUploadRequest, *documentUploadRequest, error)
}

type recommendationCatalogUseCase interface {
	BuildAllowedCandidates(ctx context.Context, preferences dto.RecommendationPreferenceInput) ([]dto.AIAllowedCandidate, error)
	FilterRecommendationsToCatalog(ctx context.Context, resp *dto.GlobalMatchAIRecommendationResponse, preferences dto.RecommendationPreferenceInput) (*dto.GlobalMatchAIRecommendationResponse, error)
}

type recommendationScholarshipUseCase interface {
	Enrich(ctx context.Context, resp *dto.GlobalMatchAIRecommendationResponse) (*dto.GlobalMatchAIRecommendationResponse, error)
}

type recommendationResultMapperUseCase interface {
	Map(resultSetID string, now time.Time, resp *dto.GlobalMatchAIRecommendationResponse) ([]model.RecommendationResult, error)
}

type defaultRecommendationDocumentUseCase struct {
	repo    repository.RecommendationRepository
	storage DocumentStorage
}

func newRecommendationDocumentUseCase(repo repository.RecommendationRepository, storage DocumentStorage) recommendationDocumentUseCase {
	return &defaultRecommendationDocumentUseCase{repo: repo, storage: storage}
}

func (u *defaultRecommendationDocumentUseCase) UploadAndPersist(ctx context.Context, userID string, documentType model.DocumentType, header *multipart.FileHeader) (*model.Document, error) {
	if err := validateUploadHeader(header); err != nil {
		return nil, err
	}
	stored, err := u.storage.Upload(ctx, UploadInput{UserID: userID, DocumentType: documentType, Header: header})
	if err != nil {
		return nil, err
	}
	doc := model.Document{
		DocumentID:       uuid.NewString(),
		UserID:           userID,
		OriginalFilename: header.Filename,
		StoragePath:      stored.StoragePath,
		PublicURL:        stored.PublicURL,
		MIMEType:         stored.MIMEType,
		SizeBytes:        stored.SizeBytes,
		DocumentType:     documentType,
		UploadedAt:       time.Now().UTC(),
	}
	created, err := u.repo.CreateDocument(ctx, doc)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func (u *defaultRecommendationDocumentUseCase) BuildUploadRequestsFromStoredDocuments(ctx context.Context, _ string, userID string, transcriptDocumentID *string, cvDocumentID *string) (*documentUploadRequest, *documentUploadRequest, error) {
	var transcriptReq *documentUploadRequest
	if transcriptDocumentID != nil {
		doc, err := u.repo.FindDocumentByIDAndUser(ctx, *transcriptDocumentID, userID)
		if err != nil {
			return nil, nil, err
		}
		header, err := fileHeaderFromStoredDocument(doc)
		if err != nil {
			return nil, nil, err
		}
		transcriptReq = &documentUploadRequest{documentType: model.DocumentTypeTranscript, header: header}
	}
	var cvReq *documentUploadRequest
	if cvDocumentID != nil {
		doc, err := u.repo.FindDocumentByIDAndUser(ctx, *cvDocumentID, userID)
		if err != nil {
			return nil, nil, err
		}
		header, err := fileHeaderFromStoredDocument(doc)
		if err != nil {
			return nil, nil, err
		}
		cvReq = &documentUploadRequest{documentType: model.DocumentTypeCV, header: header}
	}
	return transcriptReq, cvReq, nil
}

type defaultRecommendationCatalogUseCase struct {
	repo repository.RecommendationRepository
}

func newRecommendationCatalogUseCase(repo repository.RecommendationRepository) recommendationCatalogUseCase {
	return &defaultRecommendationCatalogUseCase{repo: repo}
}

func (u *defaultRecommendationCatalogUseCase) BuildAllowedCandidates(ctx context.Context, preferences dto.RecommendationPreferenceInput) ([]dto.AIAllowedCandidate, error) {
	countryCodes, err := u.repo.ListRecommendationCountryCodes(ctx)
	if err != nil {
		return nil, err
	}
	preferredCountryCodes := matchPreferredCountryCodes(preferences.Countries, countryCodes)
	candidates, err := u.repo.FindRecommendationAllowedCandidates(ctx, preferredCountryCodes, recommendationAllowedCandidateLimit)
	if err != nil {
		return nil, err
	}
	allowed := make([]dto.AIAllowedCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate.ProgramID) == "" {
			continue
		}
		allowed = append(allowed, dto.AIAllowedCandidate{
			ProgramID:             candidate.ProgramID,
			ProgramName:           candidate.ProgramName,
			UniversityName:        candidate.UniversityName,
			Country:               countryCodeDisplayName(candidate.CountryCode),
			OfficialProgramURL:    strings.TrimSpace(candidate.OfficialProgramURL),
			OfficialUniversityURL: strings.TrimSpace(candidate.OfficialUniversityURL),
		})
	}
	return allowed, nil
}

func (u *defaultRecommendationCatalogUseCase) FilterRecommendationsToCatalog(ctx context.Context, resp *dto.GlobalMatchAIRecommendationResponse, preferences dto.RecommendationPreferenceInput) (*dto.GlobalMatchAIRecommendationResponse, error) {
	if resp == nil {
		return nil, errs.ErrInvalidInput
	}
	lookups := make([]repository.RecommendationProgramLookup, 0, len(resp.TopRecommendations))
	for _, item := range resp.TopRecommendations {
		if item.ProgramID != nil && strings.TrimSpace(*item.ProgramID) != "" {
			continue
		}
		lookups = append(lookups, repository.RecommendationProgramLookup{UniversityName: item.UniversityName, ProgramName: item.ProgramName})
	}

	matchedProgramIDs := make(map[repository.RecommendationProgramLookup]string)
	if len(lookups) > 0 {
		matches, err := u.repo.FindMatchingPrograms(ctx, lookups)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			key := repository.RecommendationProgramLookup{
				UniversityName: normalizeRecommendationCatalogValue(match.UniversityName),
				ProgramName:    normalizeRecommendationCatalogValue(match.ProgramName),
			}
			matchedProgramIDs[key] = match.ProgramID
		}
	}

	filtered := *resp
	filtered.TopRecommendations = make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(resp.TopRecommendations))
	for _, item := range resp.TopRecommendations {
		if item.ProgramID != nil && strings.TrimSpace(*item.ProgramID) != "" {
			filtered.TopRecommendations = append(filtered.TopRecommendations, item)
			continue
		}
		key := repository.RecommendationProgramLookup{
			UniversityName: normalizeRecommendationCatalogValue(item.UniversityName),
			ProgramName:    normalizeRecommendationCatalogValue(item.ProgramName),
		}
		programID, ok := matchedProgramIDs[key]
		if !ok {
			continue
		}
		cloned := item
		cloned.ProgramID = &programID
		filtered.TopRecommendations = append(filtered.TopRecommendations, cloned)
	}
	if len(filtered.TopRecommendations) == 0 {
		return nil, errs.ErrExternalService
	}
	filtered.TopRecommendations = prioritizeRecommendations(filtered.TopRecommendations, preferences.Countries)
	for idx := range filtered.TopRecommendations {
		filtered.TopRecommendations[idx].Rank = idx + 1
	}
	return &filtered, nil
}

type defaultRecommendationScholarshipUseCase struct {
	repo repository.RecommendationRepository
}

func newRecommendationScholarshipUseCase(repo repository.RecommendationRepository) recommendationScholarshipUseCase {
	return &defaultRecommendationScholarshipUseCase{repo: repo}
}

func (u *defaultRecommendationScholarshipUseCase) Enrich(ctx context.Context, resp *dto.GlobalMatchAIRecommendationResponse) (*dto.GlobalMatchAIRecommendationResponse, error) {
	if resp == nil {
		return nil, errs.ErrInvalidInput
	}
	programIDs := make([]string, 0, len(resp.TopRecommendations))
	seen := make(map[string]struct{}, len(resp.TopRecommendations))
	for _, item := range resp.TopRecommendations {
		if item.ProgramID == nil || strings.TrimSpace(*item.ProgramID) == "" {
			continue
		}
		if _, ok := seen[*item.ProgramID]; ok {
			continue
		}
		seen[*item.ProgramID] = struct{}{}
		programIDs = append(programIDs, *item.ProgramID)
	}
	if len(programIDs) == 0 {
		return resp, nil
	}
	matches, err := u.repo.FindScholarshipMatches(ctx, programIDs)
	if err != nil {
		return nil, err
	}
	type scholarshipLink struct {
		fundingID   string
		admissionID string
	}
	type scholarshipMatchAggregate struct {
		link          scholarshipLink
		fundingIDs    map[string]struct{}
		admissionSeen map[string]struct{}
	}
	matchIndex := make(map[string]*scholarshipMatchAggregate, len(matches))
	for _, match := range matches {
		key := scholarshipMatchKey(match.ProgramID, match.ScholarshipName)
		aggregate, ok := matchIndex[key]
		if !ok {
			matchIndex[key] = &scholarshipMatchAggregate{
				link: scholarshipLink{fundingID: match.FundingID, admissionID: match.AdmissionID},
				fundingIDs: map[string]struct{}{
					match.FundingID: {},
				},
				admissionSeen: map[string]struct{}{},
			}
			if strings.TrimSpace(match.AdmissionID) != "" {
				matchIndex[key].admissionSeen[match.AdmissionID] = struct{}{}
			}
			continue
		}
		if strings.TrimSpace(match.FundingID) != "" {
			aggregate.fundingIDs[match.FundingID] = struct{}{}
		}
		if strings.TrimSpace(aggregate.link.admissionID) == "" && strings.TrimSpace(match.AdmissionID) != "" {
			aggregate.link.admissionID = match.AdmissionID
		}
		if strings.TrimSpace(match.AdmissionID) != "" {
			aggregate.admissionSeen[match.AdmissionID] = struct{}{}
		}
	}
	clone := *resp
	clone.TopRecommendations = make([]dto.GlobalMatchAITopRecommendationResponse, 0, len(resp.TopRecommendations))
	for _, item := range resp.TopRecommendations {
		copied := item
		copied.ScholarshipRecommendations = append([]dto.GlobalMatchAIScholarshipRecommendationResponse(nil), item.ScholarshipRecommendations...)
		if copied.ProgramID != nil && strings.TrimSpace(*copied.ProgramID) != "" {
			for idx := range copied.ScholarshipRecommendations {
				key := scholarshipMatchKey(*copied.ProgramID, copied.ScholarshipRecommendations[idx].ScholarshipName)
				aggregate, ok := matchIndex[key]
				if !ok || len(aggregate.fundingIDs) != 1 {
					continue
				}
				copied.ScholarshipRecommendations[idx].FundingID = optionalStringPtr(aggregate.link.fundingID)
				copied.ScholarshipRecommendations[idx].AdmissionID = optionalStringPtr(aggregate.link.admissionID)
			}
		}
		clone.TopRecommendations = append(clone.TopRecommendations, copied)
	}
	return &clone, nil
}

type defaultRecommendationResultMapperUseCase struct{}

func newRecommendationResultMapperUseCase() recommendationResultMapperUseCase {
	return &defaultRecommendationResultMapperUseCase{}
}

func (m *defaultRecommendationResultMapperUseCase) Map(resultSetID string, now time.Time, resp *dto.GlobalMatchAIRecommendationResponse) ([]model.RecommendationResult, error) {
	if resp == nil {
		return nil, errs.ErrInvalidInput
	}
	rows := make([]model.RecommendationResult, 0, len(resp.TopRecommendations))
	for _, item := range resp.TopRecommendations {
		scoreBreakdownJSON, err := json.Marshal(item.ScoreBreakdown)
		if err != nil {
			return nil, err
		}
		preferenceReasoningJSON, err := json.Marshal(item.PreferenceReasoning)
		if err != nil {
			return nil, err
		}
		matchEvidenceJSON, err := json.Marshal(item.MatchEvidence)
		if err != nil {
			return nil, err
		}
		scholarshipJSON, err := json.Marshal(item.ScholarshipRecommendations)
		if err != nil {
			return nil, err
		}
		prosJSON, err := json.Marshal(item.Pros)
		if err != nil {
			return nil, err
		}
		consJSON, err := json.Marshal(item.Cons)
		if err != nil {
			return nil, err
		}
		rawJSON, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		rows = append(rows, model.RecommendationResult{
			RecResultID:                    uuid.NewString(),
			ResultSetID:                    resultSetID,
			ProgramID:                      item.ProgramID,
			RankNo:                         item.Rank,
			UniversityName:                 item.UniversityName,
			ProgramName:                    item.ProgramName,
			Country:                        item.Country,
			FitScore:                       item.FitScore,
			AdmissionChanceScore:           item.AdmissionChanceScore,
			OverallRecommendationScore:     item.OverallRecommendationScore,
			FitLevel:                       item.FitLevel,
			AdmissionDifficulty:            item.AdmissionDifficulty,
			ScoreBreakdownJSON:             string(scoreBreakdownJSON),
			Overview:                       item.Overview,
			WhyThisUniversity:              item.WhyThisUniversity,
			WhyThisProgram:                 item.WhyThisProgram,
			PreferenceReasoningJSON:        string(preferenceReasoningJSON),
			MatchEvidenceJSON:              string(matchEvidenceJSON),
			ScholarshipRecommendationsJSON: string(scholarshipJSON),
			ReasonSummary:                  resp.SelectionReasoning,
			ProsJSON:                       string(prosJSON),
			ConsJSON:                       string(consJSON),
			RawRecommendationJSON:          string(rawJSON),
			CreatedAt:                      now,
		})
	}
	return rows, nil
}

func scholarshipMatchKey(programID, scholarshipName string) string {
	return strings.TrimSpace(programID) + "\x00" + normalizeRecommendationCatalogValue(scholarshipName)
}

func fileHeaderFromStoredDocument(doc model.Document) (*multipart.FileHeader, error) {
	file, err := os.Open(doc.StoragePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", doc.OriginalFilename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, "/", bytes.NewReader(body.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(MaxDocumentSizeBytes * 2); err != nil {
		return nil, err
	}
	files := req.MultipartForm.File["file"]
	if len(files) == 0 {
		return nil, errs.ErrInvalidInput
	}
	return files[0], nil
}
