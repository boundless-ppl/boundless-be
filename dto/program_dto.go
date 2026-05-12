package dto

type ProgramListQuery struct {
	Page         int    `form:"page"`
	PageSize     int    `form:"page_size"`
	Search       string `form:"search"`
	Negara       string `form:"negara"`
	DeadlineFrom string `form:"deadline_from"` // YYYY-MM-DD, optional
	SortBy       string `form:"sort_by"`       // "deadline" (default) | "nama"
	SortOrder    string `form:"sort_order"`    // "asc" (default) | "desc"
}

type ProgramUniversityResponse struct {
	UniversityID string `json:"university_id"`
	Nama         string `json:"nama"`
	Kota         string `json:"kota"`
	Negara       string `json:"negara"`
	Ranking      *int   `json:"ranking,omitempty"`
	Website      string `json:"website,omitempty"`
}

type ProgramListItemResponse struct {
	ProgramID        string                    `json:"program_id"`
	Nama             string                    `json:"nama"`
	Jenjang          string                    `json:"jenjang"`
	Bahasa           string                    `json:"bahasa"`
	Universitas      ProgramUniversityResponse `json:"universitas"`
	EarliestDeadline string                    `json:"earliest_deadline"`
}

type ProgramListResponse struct {
	Data      []ProgramListItemResponse `json:"data"`
	Total     int                       `json:"total"`
	Page      int                       `json:"page"`
	PageSize  int                       `json:"page_size"`
	TotalPage int                       `json:"total_pages"`
}

type AdmissionPathResponse struct {
	AdmissionID        string `json:"admission_id"`
	Nama               string `json:"nama"`
	Intake             string `json:"intake"`
	Deadline           string `json:"deadline"`
	RequiresSupervisor bool   `json:"requires_supervisor"`
	WebsiteURL         string `json:"website_url"`
}

type ProgramFundingResponse struct {
	FundingID      string   `json:"funding_id"`
	NamaBeasiswa   string   `json:"nama_beasiswa"`
	Provider       string   `json:"provider"`
	TipePembiayaan string   `json:"tipe_pembiayaan"`
	Deskripsi      string   `json:"deskripsi,omitempty"`
	Website        string   `json:"website,omitempty"`
	Persyaratan    []string `json:"persyaratan"`
	Benefit        []string `json:"benefit"`
}

type ProgramDetailResponse struct {
	ProgramID      string                    `json:"program_id"`
	Nama           string                    `json:"nama"`
	Jenjang        string                    `json:"jenjang"`
	Bahasa         string                    `json:"bahasa"`
	ProgramURL     string                    `json:"program_url,omitempty"`
	Universitas    ProgramUniversityResponse `json:"universitas"`
	AdmissionPaths []AdmissionPathResponse   `json:"admission_paths"`
	Funding        []ProgramFundingResponse  `json:"funding"`
}
