package models

import "github.com/carlosbenavides23/CertPhish/internal/event"

// Entry is the acquisition/parser envelope, not an external wire message.
type Entry struct {
	// Barrier acknowledges all earlier handoffs before a worker generation restarts.
	Barrier     chan struct{} `json:"-"`
	Data        Data
	MessageType string
}

type Data struct {
	InternalEvent *event.Event `json:"-"`
	CertIndex     uint64       `json:"cert_index"`
	CertLink      string       `json:"cert_link"`
	Chain         []LeafCert   `json:"chain,omitempty"`
	LeafCert      LeafCert     `json:"leaf_cert"`
	Seen          float64      `json:"seen"`
	Source        Source       `json:"source"`
	UpdateType    string       `json:"update_type"`
}

const (
	SourceIsTiled   = "tiled"
	SourceIsRFC6962 = "rfc6962"
)

type Source struct {
	Name          string  `json:"name"`
	URL           string  `json:"url"`
	Timestamp     float64 `json:"timestamp"`
	Operator      string  `json:"-"`
	NormalizedURL string  `json:"-"`
	Type          string  `json:"type"`
}

type LeafCert struct {
	AllDomains         []string   `json:"all_domains"`
	AsDER              string     `json:"as_der,omitempty"`
	Extensions         Extensions `json:"extensions"`
	Fingerprint        string     `json:"fingerprint"`
	SHA1               string     `json:"sha1"`
	SHA256             string     `json:"sha256"`
	NotAfter           int64      `json:"not_after"`
	NotBefore          int64      `json:"not_before"`
	SerialNumber       string     `json:"serial_number"`
	SignatureAlgorithm string     `json:"signature_algorithm"`
	Subject            Subject    `json:"subject"`
	Issuer             Subject    `json:"issuer"`
	IsCA               bool       `json:"is_ca"`
}

type Subject struct {
	C            *string `json:"C"`
	CN           *string `json:"CN"`
	L            *string `json:"L"`
	O            *string `json:"O"`
	OU           *string `json:"OU"`
	ST           *string `json:"ST"`
	Aggregated   *string `json:"aggregated"`
	EmailAddress *string `json:"email_address"`
}

type Extensions struct {
	AuthorityInfoAccess           *string `json:"authorityInfoAccess,omitempty"`
	AuthorityKeyIdentifier        *string `json:"authorityKeyIdentifier,omitempty"`
	BasicConstraints              *string `json:"basicConstraints,omitempty"`
	CertificatePolicies           *string `json:"certificatePolicies,omitempty"`
	CtlSignedCertificateTimestamp *string `json:"ctlSignedCertificateTimestamp,omitempty"`
	ExtendedKeyUsage              *string `json:"extendedKeyUsage,omitempty"`
	KeyUsage                      *string `json:"keyUsage,omitempty"`
	SubjectAltName                *string `json:"subjectAltName,omitempty"`
	SubjectKeyIdentifier          *string `json:"subjectKeyIdentifier,omitempty"`
	CTLPoisonByte                 bool    `json:"ctlPoisonByte,omitempty"`
}
