package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"boundless-be/errs"
	"boundless-be/model"
)

type ProgramListFilter struct {
	Page         int
	PageSize     int
	Search       string
	Negara       string
	DeadlineFrom string // YYYY-MM-DD
	SortBy       string // "deadline" | "nama"
	SortOrder    string // "asc" | "desc"
}

var sortColSQL = map[string]string{
	"deadline": "MIN(ap.deadline)",
	"nama":     "p.nama",
}

type ProgramItem struct {
	ProgramID          string
	Nama               string
	Jenjang            string
	Bahasa             string
	ProgramURL         string
	UniversityID       string
	UniversityNama     string
	UniversityKota     string
	UniversityNegaraID string
	NamaNegaraLabel    string
	UniversityRanking  *int
	UniversityWebsite  string
	EarliestDeadline   string // YYYY-MM-DD
}

type ProgramListResult struct {
	Data      []ProgramItem
	Total     int
	Page      int
	PageSize  int
	TotalPage int
}

type ProgramAdmissionPath struct {
	AdmissionID        string
	Nama               string
	Intake             string
	Deadline           string // YYYY-MM-DD
	RequiresSupervisor bool
	WebsiteURL         string
}

type ProgramFunding struct {
	FundingID      string
	NamaBeasiswa   string
	Provider       string
	TipePembiayaan model.FundingType
	Deskripsi      string
	Website        string
	Persyaratan    []string
	Benefit        []string
}

type ProgramDetail struct {
	ProgramID          string
	Nama               string
	Jenjang            string
	Bahasa             string
	ProgramURL         string
	UniversityID       string
	UniversityNama     string
	UniversityKota     string
	UniversityNegaraID string
	NamaNegaraLabel    string
	UniversityRanking  *int
	UniversityWebsite  string
	AdmissionPaths     []ProgramAdmissionPath
	Funding            []ProgramFunding
}

type ProgramRepository interface {
	List(ctx context.Context, filter ProgramListFilter) (ProgramListResult, error)
	FindByID(ctx context.Context, id string) (ProgramDetail, error)
}

type DBProgramRepository struct {
	db *sql.DB
}

func NewProgramRepository(db *sql.DB) *DBProgramRepository {
	return &DBProgramRepository{db: db}
}

func (r *DBProgramRepository) List(ctx context.Context, filter ProgramListFilter) (ProgramListResult, error) {
	countryExpr := countryLabelSQL("u.negara_id")
	whereParts := []string{"ap.deadline >= NOW()"}
	args := make([]any, 0, 6)
	argPos := 1

	if s := strings.TrimSpace(filter.Search); s != "" {
		whereParts = append(whereParts, fmt.Sprintf(
			"(p.nama ILIKE $%d OR u.nama ILIKE $%d OR %s ILIKE $%d OR u.negara_id ILIKE $%d)",
			argPos, argPos, countryExpr, argPos, argPos,
		))
		args = append(args, "%"+s+"%")
		argPos++
	}

	if s := strings.TrimSpace(filter.Negara); s != "" {
		whereParts = append(whereParts, fmt.Sprintf(
			"(LOWER(%s) = LOWER($%d) OR LOWER(u.negara_id) = LOWER($%d))",
			countryExpr, argPos, argPos,
		))
		args = append(args, s)
		argPos++
	}

	if s := strings.TrimSpace(filter.DeadlineFrom); s != "" {
		whereParts = append(whereParts, fmt.Sprintf("ap.deadline >= $%d::date", argPos))
		args = append(args, s)
		argPos++
	}

	whereClause := strings.Join(whereParts, " AND ")

	countQuery := `
		SELECT COUNT(DISTINCT p.program_id)
		FROM programs p
		INNER JOIN universities u ON u.id = p.university_id
		INNER JOIN admission_paths ap ON ap.program_id = p.program_id
		WHERE ` + whereClause

	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return ProgramListResult{}, fmt.Errorf("count programs: %w", err)
	}

	// local lookup is a second safety net against injection.
	sortCol := sortColSQL[filter.SortBy]
	if sortCol == "" {
		sortCol = sortColSQL["deadline"]
	}
	sortDir := strings.ToUpper(filter.SortOrder)
	if sortDir != "ASC" && sortDir != "DESC" {
		sortDir = "ASC"
	}
	var orderClause string
	if filter.SortBy == "nama" {
		orderClause = fmt.Sprintf("p.nama %s, MIN(ap.deadline) ASC", sortDir)
	} else {
		orderClause = fmt.Sprintf("MIN(ap.deadline) %s, p.nama ASC", sortDir)
	}

	offset := (filter.Page - 1) * filter.PageSize
	listQuery := `
		SELECT
			p.program_id,
			p.nama,
			p.jenjang,
			p.bahasa,
			COALESCE(p.program_url, ''),
			u.id,
			u.nama,
			u.kota,
			u.negara_id,
			COALESCE(` + countryExpr + `, ''),
			u.ranking,
			COALESCE(u.website, ''),
			TO_CHAR(MIN(ap.deadline), 'YYYY-MM-DD')
		FROM programs p
		INNER JOIN universities u ON u.id = p.university_id
		INNER JOIN admission_paths ap ON ap.program_id = p.program_id
		WHERE ` + whereClause + `
		GROUP BY p.program_id, p.nama, p.jenjang, p.bahasa, p.program_url,
		         u.id, u.nama, u.kota, u.negara_id, u.ranking, u.website
		ORDER BY ` + orderClause + `
		LIMIT $` + fmt.Sprintf("%d", argPos) + ` OFFSET $` + fmt.Sprintf("%d", argPos+1)

	listArgs := append(args, filter.PageSize, offset)
	rows, err := r.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return ProgramListResult{}, fmt.Errorf("list programs: %w", err)
	}
	defer rows.Close()

	items := make([]ProgramItem, 0)
	for rows.Next() {
		var item ProgramItem
		var ranking sql.NullInt64
		if err := rows.Scan(
			&item.ProgramID,
			&item.Nama,
			&item.Jenjang,
			&item.Bahasa,
			&item.ProgramURL,
			&item.UniversityID,
			&item.UniversityNama,
			&item.UniversityKota,
			&item.UniversityNegaraID,
			&item.NamaNegaraLabel,
			&ranking,
			&item.UniversityWebsite,
			&item.EarliestDeadline,
		); err != nil {
			return ProgramListResult{}, fmt.Errorf("scan program: %w", err)
		}
		if ranking.Valid {
			v := int(ranking.Int64)
			item.UniversityRanking = &v
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ProgramListResult{}, fmt.Errorf("iterate programs: %w", err)
	}

	totalPage := 0
	if total > 0 {
		totalPage = (total + filter.PageSize - 1) / filter.PageSize
	}

	return ProgramListResult{
		Data:      items,
		Total:     total,
		Page:      filter.Page,
		PageSize:  filter.PageSize,
		TotalPage: totalPage,
	}, nil
}

func (r *DBProgramRepository) FindByID(ctx context.Context, id string) (ProgramDetail, error) {
	countryExpr := countryLabelSQL("u.negara_id")
	query := `
		SELECT
			p.program_id,
			p.nama,
			p.jenjang,
			p.bahasa,
			COALESCE(p.program_url, ''),
			u.id,
			u.nama,
			u.kota,
			u.negara_id,
			COALESCE(` + countryExpr + `, ''),
			u.ranking,
			COALESCE(u.website, '')
		FROM programs p
		INNER JOIN universities u ON u.id = p.university_id
		WHERE p.program_id = $1
	`

	var detail ProgramDetail
	var ranking sql.NullInt64
	if err := r.db.QueryRowContext(ctx, query, id).Scan(
		&detail.ProgramID,
		&detail.Nama,
		&detail.Jenjang,
		&detail.Bahasa,
		&detail.ProgramURL,
		&detail.UniversityID,
		&detail.UniversityNama,
		&detail.UniversityKota,
		&detail.UniversityNegaraID,
		&detail.NamaNegaraLabel,
		&ranking,
		&detail.UniversityWebsite,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ProgramDetail{}, errs.ErrProgramNotFound
		}
		return ProgramDetail{}, fmt.Errorf("find program: %w", err)
	}
	if ranking.Valid {
		v := int(ranking.Int64)
		detail.UniversityRanking = &v
	}

	paths, err := r.findActiveAdmissionPaths(ctx, id)
	if err != nil {
		paths = []ProgramAdmissionPath{}
	}
	detail.AdmissionPaths = paths

	admissionIDs := make([]string, 0, len(paths))
	for _, p := range paths {
		admissionIDs = append(admissionIDs, p.AdmissionID)
	}

	fundings, err := r.findFundingForAdmissions(ctx, admissionIDs)
	if err != nil {
		fundings = []ProgramFunding{}
	}
	detail.Funding = fundings

	return detail, nil
}

func (r *DBProgramRepository) findActiveAdmissionPaths(ctx context.Context, programID string) ([]ProgramAdmissionPath, error) {
	query := `
		SELECT
			ap.admission_id,
			ap.nama,
			COALESCE(ap.intake, ''),
			TO_CHAR(ap.deadline, 'YYYY-MM-DD'),
			ap.requires_supervisor,
			COALESCE(ap.website_url, '')
		FROM admission_paths ap
		WHERE ap.program_id = $1
		  AND ap.deadline >= NOW()
		ORDER BY ap.deadline ASC
	`
	rows, err := r.db.QueryContext(ctx, query, programID)
	if err != nil {
		return nil, fmt.Errorf("find admission paths: %w", err)
	}
	defer rows.Close()

	items := make([]ProgramAdmissionPath, 0)
	for rows.Next() {
		var p ProgramAdmissionPath
		if err := rows.Scan(
			&p.AdmissionID,
			&p.Nama,
			&p.Intake,
			&p.Deadline,
			&p.RequiresSupervisor,
			&p.WebsiteURL,
		); err != nil {
			return nil, fmt.Errorf("scan admission path: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admission paths: %w", err)
	}
	return items, nil
}

func (r *DBProgramRepository) findFundingForAdmissions(ctx context.Context, admissionIDs []string) ([]ProgramFunding, error) {
	if len(admissionIDs) == 0 {
		return []ProgramFunding{}, nil
	}

	placeholders, placeholderArgs := buildInClause(admissionIDs, 1)
	query := `
		SELECT
			fo.funding_id,
			fo.nama_beasiswa,
			fo.provider,
			fo.tipe_pembiayaan,
			COALESCE(fo.deskripsi, ''),
			COALESCE(fo.website, '')
		FROM admission_funding af
		INNER JOIN funding_options fo ON fo.funding_id = af.funding_id
		WHERE af.admission_id IN (` + placeholders + `)
		GROUP BY fo.funding_id, fo.nama_beasiswa, fo.provider, fo.tipe_pembiayaan, fo.deskripsi, fo.website
		ORDER BY fo.nama_beasiswa ASC
	`
	rows, err := r.db.QueryContext(ctx, query, placeholderArgs...)
	if err != nil {
		return nil, fmt.Errorf("find funding options: %w", err)
	}
	defer rows.Close()

	fundings := make([]ProgramFunding, 0)
	fundingIDs := make([]string, 0)
	for rows.Next() {
		var f ProgramFunding
		if err := rows.Scan(
			&f.FundingID,
			&f.NamaBeasiswa,
			&f.Provider,
			&f.TipePembiayaan,
			&f.Deskripsi,
			&f.Website,
		); err != nil {
			return nil, fmt.Errorf("scan funding option: %w", err)
		}
		f.Persyaratan = []string{}
		f.Benefit = []string{}
		fundings = append(fundings, f)
		fundingIDs = append(fundingIDs, f.FundingID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate funding options: %w", err)
	}

	if len(fundingIDs) == 0 {
		return fundings, nil
	}

	reqMap, err := r.findRequirementsByFundingIDs(ctx, fundingIDs)
	if err != nil {
		reqMap = map[string][]string{}
	}
	benefitMap, err := r.findBenefitsByFundingIDs(ctx, fundingIDs)
	if err != nil {
		benefitMap = map[string][]string{}
	}

	for i, f := range fundings {
		if reqs, ok := reqMap[f.FundingID]; ok {
			fundings[i].Persyaratan = reqs
		}
		if benefits, ok := benefitMap[f.FundingID]; ok {
			fundings[i].Benefit = benefits
		}
	}

	return fundings, nil
}

func (r *DBProgramRepository) findRequirementsByFundingIDs(ctx context.Context, fundingIDs []string) (map[string][]string, error) {
	placeholders, args := buildInClause(fundingIDs, 1)
	query := `
		SELECT fr.funding_id, COALESCE(NULLIF(rc.label, ''), fr.req_catalog_id::text)
		FROM funding_requirements fr
		LEFT JOIN requirement_catalog rc ON rc.req_catalog_id = fr.req_catalog_id
		WHERE fr.funding_id IN (` + placeholders + `)
		ORDER BY fr.funding_id, fr.sort_order ASC, fr.funding_req_id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find requirements: %w", err)
	}
	defer rows.Close()

	result := make(map[string][]string)
	for rows.Next() {
		var fundingID, label string
		if err := rows.Scan(&fundingID, &label); err != nil {
			return nil, fmt.Errorf("scan requirement: %w", err)
		}
		result[fundingID] = append(result[fundingID], label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate requirements: %w", err)
	}
	return result, nil
}

func (r *DBProgramRepository) findBenefitsByFundingIDs(ctx context.Context, fundingIDs []string) (map[string][]string, error) {
	placeholders, args := buildInClause(fundingIDs, 1)
	query := `
		SELECT fb.funding_id,
			CASE
				WHEN COALESCE(NULLIF(TRIM(fb.value_text), ''), '') <> ''
					THEN COALESCE(NULLIF(bc.label, ''), fb.benefit_id::text) || ': ' || fb.value_text
				ELSE COALESCE(NULLIF(bc.label, ''), fb.benefit_id::text)
			END
		FROM funding_benefits fb
		LEFT JOIN benefit_catalog bc ON bc.benefit_id = fb.benefit_id
		WHERE fb.funding_id IN (` + placeholders + `)
		ORDER BY fb.funding_id, fb.sort_order ASC, fb.funding_benefit_id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find benefits: %w", err)
	}
	defer rows.Close()

	result := make(map[string][]string)
	for rows.Next() {
		var fundingID, label string
		if err := rows.Scan(&fundingID, &label); err != nil {
			return nil, fmt.Errorf("scan benefit: %w", err)
		}
		result[fundingID] = append(result[fundingID], label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate benefits: %w", err)
	}
	return result, nil
}

// buildInClause builds parameterized IN placeholders starting at startPos.
func buildInClause(ids []string, startPos int) (string, []any) {
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", startPos+i)
		args[i] = id
	}
	return strings.Join(placeholders, ", "), args
}
