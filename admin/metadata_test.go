package admin

import (
	"strings"
	"testing"

	"github.com/GoAdminGroup/go-admin/modules/db"
	"github.com/GoAdminGroup/go-admin/template/types/form"
)

// ── mapDBType ─────────────────────────────────────────────────────────────────

func TestMapDBTypeSmallint(t *testing.T) {
	col := columnMeta{DataType: "smallint"}
	if got := mapDBType(col); got != db.Smallint {
		t.Fatalf("expected Smallint, got %v", got)
	}
}

func TestMapDBTypeInteger(t *testing.T) {
	col := columnMeta{DataType: "integer"}
	if got := mapDBType(col); got != db.Int4 {
		t.Fatalf("expected Int4, got %v", got)
	}
}

func TestMapDBTypeBigint(t *testing.T) {
	col := columnMeta{DataType: "bigint"}
	if got := mapDBType(col); got != db.Bigint {
		t.Fatalf("expected Bigint, got %v", got)
	}
}

func TestMapDBTypeNumeric(t *testing.T) {
	col := columnMeta{DataType: "numeric"}
	if got := mapDBType(col); got != db.Numeric {
		t.Fatalf("expected Numeric, got %v", got)
	}
}

func TestMapDBTypeDecimal(t *testing.T) {
	col := columnMeta{DataType: "decimal"}
	if got := mapDBType(col); got != db.Numeric {
		t.Fatalf("expected Numeric for decimal, got %v", got)
	}
}

func TestMapDBTypeReal(t *testing.T) {
	col := columnMeta{DataType: "real"}
	if got := mapDBType(col); got != db.Real {
		t.Fatalf("expected Real, got %v", got)
	}
}

func TestMapDBTypeDoublePrecision(t *testing.T) {
	col := columnMeta{DataType: "double precision"}
	if got := mapDBType(col); got != db.Doubleprecision {
		t.Fatalf("expected Doubleprecision, got %v", got)
	}
}

func TestMapDBTypeBoolean(t *testing.T) {
	col := columnMeta{DataType: "boolean"}
	if got := mapDBType(col); got != db.Bool {
		t.Fatalf("expected Bool, got %v", got)
	}
}

func TestMapDBTypeDate(t *testing.T) {
	col := columnMeta{DataType: "date"}
	if got := mapDBType(col); got != db.Date {
		t.Fatalf("expected Date, got %v", got)
	}
}

func TestMapDBTypeTimestampWithTZ(t *testing.T) {
	col := columnMeta{DataType: "timestamp with time zone"}
	if got := mapDBType(col); got != db.Timestamp {
		t.Fatalf("expected Timestamp, got %v", got)
	}
}

func TestMapDBTypeTimestampWithoutTZ(t *testing.T) {
	col := columnMeta{DataType: "timestamp without time zone"}
	if got := mapDBType(col); got != db.Timestamp {
		t.Fatalf("expected Timestamp, got %v", got)
	}
}

func TestMapDBTypeJSON(t *testing.T) {
	col := columnMeta{DataType: "json"}
	if got := mapDBType(col); got != db.JSON {
		t.Fatalf("expected JSON, got %v", got)
	}
}

func TestMapDBTypeJSONB(t *testing.T) {
	col := columnMeta{DataType: "jsonb"}
	if got := mapDBType(col); got != db.JSON {
		t.Fatalf("expected JSON for jsonb, got %v", got)
	}
}

func TestMapDBTypeUUID(t *testing.T) {
	col := columnMeta{DataType: "uuid"}
	if got := mapDBType(col); got != db.UUID {
		t.Fatalf("expected UUID, got %v", got)
	}
}

func TestMapDBTypeCharacterVarying(t *testing.T) {
	col := columnMeta{DataType: "character varying"}
	if got := mapDBType(col); got != db.Varchar {
		t.Fatalf("expected Varchar for character varying, got %v", got)
	}
}

func TestMapDBTypeText(t *testing.T) {
	col := columnMeta{DataType: "text"}
	if got := mapDBType(col); got != db.Varchar {
		t.Fatalf("expected Varchar for text, got %v", got)
	}
}

func TestMapDBTypeCharacter(t *testing.T) {
	col := columnMeta{DataType: "character"}
	if got := mapDBType(col); got != db.Varchar {
		t.Fatalf("expected Varchar for character, got %v", got)
	}
}

// UDT fallback path

func TestMapDBTypeUDTInt2(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "int2"}
	if got := mapDBType(col); got != db.Int2 {
		t.Fatalf("expected Int2 for udt int2, got %v", got)
	}
}

func TestMapDBTypeUDTInt4(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "int4"}
	if got := mapDBType(col); got != db.Int4 {
		t.Fatalf("expected Int4 for udt int4, got %v", got)
	}
}

func TestMapDBTypeUDTInt8(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "int8"}
	if got := mapDBType(col); got != db.Int8 {
		t.Fatalf("expected Int8 for udt int8, got %v", got)
	}
}

func TestMapDBTypeUDTUUID(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "uuid"}
	if got := mapDBType(col); got != db.UUID {
		t.Fatalf("expected UUID for udt uuid, got %v", got)
	}
}

func TestMapDBTypeUDTBool(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "bool"}
	if got := mapDBType(col); got != db.Bool {
		t.Fatalf("expected Bool for udt bool, got %v", got)
	}
}

func TestMapDBTypeUDTTimestamptz(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "timestamptz"}
	if got := mapDBType(col); got != db.Timestamp {
		t.Fatalf("expected Timestamp for udt timestamptz, got %v", got)
	}
}

func TestMapDBTypeUDTJSON(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "json"}
	if got := mapDBType(col); got != db.JSON {
		t.Fatalf("expected JSON for udt json, got %v", got)
	}
}

func TestMapDBTypeUDTJSONB(t *testing.T) {
	col := columnMeta{DataType: "USER-DEFINED", UDTName: "jsonb"}
	if got := mapDBType(col); got != db.JSON {
		t.Fatalf("expected JSON for udt jsonb, got %v", got)
	}
}

func TestMapDBTypeUnknownDefaultsToVarchar(t *testing.T) {
	col := columnMeta{DataType: "unknown_type", UDTName: "also_unknown"}
	if got := mapDBType(col); got != db.Varchar {
		t.Fatalf("expected Varchar as default for unknown type, got %v", got)
	}
}

func TestMapDBTypeCaseInsensitive(t *testing.T) {
	col := columnMeta{DataType: "INTEGER"}
	if got := mapDBType(col); got != db.Int4 {
		t.Fatalf("expected Int4 for uppercase INTEGER, got %v", got)
	}
}

// ── mapFormType ───────────────────────────────────────────────────────────────

func TestMapFormTypeBooleanReturnsSwitch(t *testing.T) {
	col := columnMeta{DataType: "boolean", Name: "is_active"}
	if got := mapFormType(col); got != form.Switch {
		t.Fatalf("expected Switch for boolean, got %v", got)
	}
}

func TestMapFormTypeTimestampReturnsDatetime(t *testing.T) {
	col := columnMeta{DataType: "timestamp with time zone", Name: "created_at"}
	if got := mapFormType(col); got != form.Datetime {
		t.Fatalf("expected Datetime for timestamp, got %v", got)
	}
}

func TestMapFormTypeDateReturnsDatetime(t *testing.T) {
	col := columnMeta{DataType: "date", Name: "start_date"}
	if got := mapFormType(col); got != form.Datetime {
		t.Fatalf("expected Datetime for date, got %v", got)
	}
}

func TestMapFormTypeJSONReturnsTextArea(t *testing.T) {
	col := columnMeta{DataType: "jsonb", Name: "metadata"}
	if got := mapFormType(col); got != form.TextArea {
		t.Fatalf("expected TextArea for jsonb, got %v", got)
	}
}

func TestMapFormTypeJSONSuffixNameReturnsTextArea(t *testing.T) {
	col := columnMeta{DataType: "text", Name: "benefits_json"}
	if got := mapFormType(col); got != form.TextArea {
		t.Fatalf("expected TextArea for _json suffix column, got %v", got)
	}
}

func TestMapFormTypeJSONInNameReturnsTextArea(t *testing.T) {
	col := columnMeta{DataType: "character varying", Name: "raw_json_data"}
	if got := mapFormType(col); got != form.TextArea {
		t.Fatalf("expected TextArea for column name containing 'json', got %v", got)
	}
}

func TestMapFormTypeVarcharReturnsText(t *testing.T) {
	col := columnMeta{DataType: "character varying", Name: "email"}
	if got := mapFormType(col); got != form.Text {
		t.Fatalf("expected Text for varchar, got %v", got)
	}
}

func TestMapFormTypeIntegerReturnsText(t *testing.T) {
	col := columnMeta{DataType: "integer", Name: "amount"}
	if got := mapFormType(col); got != form.Text {
		t.Fatalf("expected Text for integer, got %v", got)
	}
}

// ── toLabel ───────────────────────────────────────────────────────────────────

func TestToLabelSingleWord(t *testing.T) {
	if got := toLabel("email"); got != "Email" {
		t.Fatalf("expected 'Email', got %q", got)
	}
}

func TestToLabelSnakeCase(t *testing.T) {
	if got := toLabel("user_id"); got != "User Id" {
		t.Fatalf("expected 'User Id', got %q", got)
	}
}

func TestToLabelMultiWord(t *testing.T) {
	if got := toLabel("payment_status_update"); got != "Payment Status Update" {
		t.Fatalf("expected 'Payment Status Update', got %q", got)
	}
}

func TestToLabelWithDashes(t *testing.T) {
	if got := toLabel("created-at"); got != "Created At" {
		t.Fatalf("expected 'Created At', got %q", got)
	}
}

func TestToLabelAllCaps(t *testing.T) {
	if got := toLabel("ID"); got != "Id" {
		t.Fatalf("expected 'Id', got %q", got)
	}
}

func TestToLabelEmpty(t *testing.T) {
	if got := toLabel(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestToLabelAdminView(t *testing.T) {
	got := toLabel("admin_payment_requests_v")
	if !strings.Contains(got, "Admin") || !strings.Contains(got, "Payment") {
		t.Fatalf("expected label to contain 'Admin' and 'Payment', got %q", got)
	}
}

// ── AdminURL ──────────────────────────────────────────────────────────────────

func TestAdminURLEmptyBaseReturnsPrefix(t *testing.T) {
	got := AdminURL("")
	if got != "/"+urlPrefix {
		t.Fatalf("expected '/%s', got %q", urlPrefix, got)
	}
}

func TestAdminURLAppendsPrefix(t *testing.T) {
	got := AdminURL("https://example.com")
	if !strings.HasSuffix(got, "/"+urlPrefix) {
		t.Fatalf("expected URL to end with /%s, got %q", urlPrefix, got)
	}
	if !strings.HasPrefix(got, "https://example.com") {
		t.Fatalf("expected URL to start with base, got %q", got)
	}
}

func TestAdminURLStripsTrailingSlash(t *testing.T) {
	got := AdminURL("https://example.com/app/")
	if strings.Contains(got, "//"+urlPrefix) {
		t.Fatalf("expected no double slash, got %q", got)
	}
}

func TestAdminURLWithSubpath(t *testing.T) {
	got := AdminURL("https://example.com/app")
	want := "https://example.com/app/" + urlPrefix
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestAdminURLWhitespaceOnlyBase(t *testing.T) {
	got := AdminURL("   ")
	if got != "/"+urlPrefix {
		t.Fatalf("expected default prefix for whitespace base, got %q", got)
	}
}
