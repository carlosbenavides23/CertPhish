// Package event defines CertPhish's collector-independent in-memory contract.
package event

import "time"

// Event contains parsed certificate evidence, not domain registration evidence.
// Nil pointers/slices mean unavailable or absent. Index zero is a valid index.
// Domains preserves the collector's SAN plus non-CA CN candidates, without normalization.
type Event struct {
	Domains                  []string
	CommonName               *string
	DNSNames                 []string // nil: no SAN extension; non-nil empty: SAN without DNS names
	Identity                 *Identity
	Issuer                   *string
	NotBefore, NotAfter      *time.Time
	Source                   Source
	Index                    uint64
	Kind                     string // certificate or precertificate
	OriginTime, ObservedTime *time.Time
}

type Identity struct {
	SHA256 string
	Scope  string // certificate_der or submitted_precertificate_der; not interchangeable
}

type Source struct{ URL, Protocol string }

// Clone transfers independent ownership of all mutable data.
func (e Event) Clone() Event {
	if e.Domains != nil {
		e.Domains = append([]string{}, e.Domains...)
	}
	if e.DNSNames != nil {
		e.DNSNames = append([]string{}, e.DNSNames...)
	}
	e.CommonName = copyPtr(e.CommonName)
	e.Issuer = copyPtr(e.Issuer)
	e.Identity = copyPtr(e.Identity)
	e.NotBefore = copyPtr(e.NotBefore)
	e.NotAfter = copyPtr(e.NotAfter)
	e.OriginTime = copyPtr(e.OriginTime)
	e.ObservedTime = copyPtr(e.ObservedTime)
	return e
}
func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
