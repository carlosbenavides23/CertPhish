// Package detection currently provides offline candidate normalization only.
// It does not classify candidates or integrate with the collector's delivery.
package detection

import "github.com/carlosbenavides23/CertPhish/internal/event"

// Key identifies a full name or pattern, never a registrable-domain grouping.
type Key struct {
	ASCII    string
	Wildcard bool
}

func (k Key) String() string {
	if k.Wildcard {
		return "*." + k.ASCII
	}
	return k.ASCII
}

// Name holds validated representations. Labels index the respective form, not raw text.
// Suffix context describes the base even when Key.Wildcard is true.
type Name struct {
	Key                        Key
	Unicode                    string
	ASCIILabels, UnicodeLabels []string
	Suffix                     SuffixContext
}

type SuffixContext struct {
	PublicSuffix string
	Registrable  string // empty: unavailable, not a guessed registration
	Subdomains   []string
	ICANN        bool // false means PRIVATE OR unlisted; not proof of either
}

type Transformations struct {
	NonASCII, ACE, RootDotRemoved, AlternateSeparator, IDNAMapped bool
}

// Occurrence is an admitted Domains entry. Candidate is -1 when rejected/limited.
// Raw is owned exact input for valid names; rejected evidence is escaped in Diagnostics.
// ExactSAN/ExactCN refer only to examined, valid metadata. False with incomplete
// metadata coverage means unknown, not evidence of absence.
type Occurrence struct {
	Index, Candidate  int
	Raw               string
	Changes           Transformations
	ExactSAN, ExactCN bool
	Code              Code // empty on success
}

// Metadata records every examined SAN/CN entry, including invalid/limited ones.
// A valid unmatched entry remains metadata and never admits a candidate.
type Metadata struct {
	Field   string // DNSNames or CommonName
	Index   int
	Raw     string // owned original on success; otherwise see Diagnostic
	Name    *Name
	Changes Transformations
	Code    Code
}

type SourceEvidence struct {
	Metadata int  // index into Result.Metadata
	Exact    bool // matches at least one admitted spelling, otherwise canonical-equivalent
}

type Candidate struct {
	Name        Name
	Occurrences []int // indices into Result.Occurrences
	Sources     []SourceEvidence
}

type Category string

const (
	Invalid     Category = "invalid_profile"
	Unsupported Category = "unsupported_address"
	Limit       Category = "resource_limit"
)

type Code string

const (
	InputLength    Code = "input_length_limit"
	CandidateCount Code = "candidate_count_limit"
	CandidateBytes Code = "candidate_bytes_limit"
	MetadataCount  Code = "metadata_count_limit"
	MetadataBytes  Code = "metadata_bytes_limit"
	OutputBytes    Code = "retained_text_limit"
	BadUTF8        Code = "invalid_utf8"
	ControlOrSpace Code = "control_or_whitespace"
	NotDNS         Code = "non_dns_syntax"
	Address        Code = "address_or_dotted_decimal"
	BadWildcard    Code = "invalid_wildcard"
	EmptyLabel     Code = "empty_label"
	BadASCII       Code = "invalid_ascii_label"
	DNSLength      Code = "dns_length"
	BadIDNA        Code = "idna_validation"
	BadACE         Code = "invalid_alabel"
)

type Diagnostic struct {
	Field      string
	Index      int // -1 for whole-field/event outcomes
	Code       Code
	Category   Category
	ByteLength int
	Evidence   string // quoted ASCII; absent for resource-limit summaries
}

// Counts partition examined entries into valid, invalid and limited. Skipped
// entries were not examined/retained; Valid includes canonical duplicates.
type Counts struct {
	Input, Examined, Valid, Invalid, Limited, Skipped int
}

type MetadataCoverage struct {
	Present  bool // distinguishes nil from present-empty
	Counts   Counts
	Complete bool
}

type Coverage struct {
	Candidates        Counts
	SAN, CN           MetadataCoverage
	Consolidated      int    // valid occurrences minus distinct keys
	Complete          bool   // normalization only, never full detection
	Outcome           string // candidates, empty_admitted_set, no_valid_candidates, incomplete
	RetainedTextBytes int    // string payload, not Go heap/RSS
}

type Versions struct {
	Policy, Limits, Profile, XNet, XText, IDNAUnicode, NormalizationUnicode, PSL string
}

// Result owns retained name data. Source/identity are observation references;
// shared certificate context remains in the caller's Event, not a duplicate DTO.
type Result struct {
	Source      event.Source
	Index       uint64
	Kind        string
	Identity    *event.Identity
	Candidates  []Candidate
	Occurrences []Occurrence
	Metadata    []Metadata
	Diagnostics []Diagnostic
	Coverage    Coverage
	Versions    Versions
}
