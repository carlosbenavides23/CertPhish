package detection

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/carlosbenavides23/CertPhish/internal/event"
)

func category(code Code) Category {
	switch code {
	case InputLength, CandidateCount, CandidateBytes, MetadataCount, MetadataBytes, OutputBytes:
		return Limit
	case Address:
		return Unsupported
	default:
		return Invalid
	}
}

func (r *Result) diagnostic(field string, index int, code Code, raw string, max int) bool {
	d := Diagnostic{Field: field, Index: index, Code: code, Category: category(code), ByteLength: len(raw)}
	if d.Category != Limit {
		d.Evidence = strconv.QuoteToASCII(raw)
		if !r.reserve(len(d.Evidence), max) {
			return false
		}
	}
	r.Diagnostics = append(r.Diagnostics, d)
	return true
}

// NormalizeEvent executes a bounded, synchronous operation. Invalid names and
// limits are explicit data outcomes; cancellation and invariant failures return
// an error and an incomplete result. It does not publish or consume results.
func (n *Normalizer) NormalizeEvent(ctx context.Context, e event.Event) (r Result, err error) {
	if n == nil || n.profile == nil || ctx == nil {
		return r, errors.New("normalization: invalid normalizer or context")
	}
	r.Versions = n.Versions()
	r.Index = e.Index
	r.Coverage.Candidates.Input = len(e.Domains)
	r.Coverage.SAN = metadataCoverage(e.DNSNames != nil, len(e.DNSNames))
	cnCount := 0
	if e.CommonName != nil {
		cnCount = 1
	}
	r.Coverage.CN = metadataCoverage(e.CommonName != nil, cnCount)
	defer func() {
		c := &r.Coverage
		c.Candidates.Skipped = c.Candidates.Input - c.Candidates.Examined
		c.SAN.Counts.Skipped = c.SAN.Counts.Input - c.SAN.Counts.Examined
		c.CN.Counts.Skipped = c.CN.Counts.Input - c.CN.Counts.Examined
		c.Complete = err == nil && c.Candidates.Skipped == 0 && c.Candidates.Limited == 0 && c.SAN.Complete && c.CN.Complete
		for _, d := range r.Diagnostics {
			if d.Category == Limit {
				c.Complete = false
			}
		}
		c.Outcome = "incomplete"
		if c.Complete {
			switch {
			case len(r.Candidates) > 0:
				c.Outcome = "candidates"
			case c.Candidates.Input == 0:
				c.Outcome = "empty_admitted_set"
			default:
				c.Outcome = "no_valid_candidates"
			}
		}
	}()
	if err = ctx.Err(); err != nil {
		return
	}
	// Observation context is owned and charged to the retained text budget too.
	refs := []string{e.Source.URL, e.Source.Protocol, e.Kind}
	if e.Identity != nil {
		refs = append(refs, e.Identity.SHA256, e.Identity.Scope)
	}
	if !fitsBytes(refs, nil, n.limits.RetainedTextBytes) {
		r.diagnostic("EventReference", -1, OutputBytes, "", n.limits.RetainedTextBytes)
		return r, nil
	}
	r.Kind = strings.Clone(e.Kind)
	r.Source = event.Source{URL: strings.Clone(e.Source.URL), Protocol: strings.Clone(e.Source.Protocol)}
	if e.Identity != nil {
		r.Identity = &event.Identity{SHA256: strings.Clone(e.Identity.SHA256), Scope: strings.Clone(e.Identity.Scope)}
	}
	for _, s := range refs {
		r.reserve(len(s), n.limits.RetainedTextBytes)
	}
	if len(e.Domains) > n.limits.Candidates {
		r.diagnostic("Domains", -1, CandidateCount, "", n.limits.RetainedTextBytes)
		return r, nil
	}
	if !fitsBytes(e.Domains, nil, n.limits.CandidateBytes) {
		r.diagnostic("Domains", -1, CandidateBytes, "", n.limits.RetainedTextBytes)
		return r, nil
	}
	keys := make(map[Key]int)
	// Exact metadata matching later uses one raw-string index, avoiding a
	// cross-product of equivalent admitted spellings and metadata entries.
	rawOccurrences := make(map[string][]int)
	for i, raw := range e.Domains {
		if err = ctx.Err(); err != nil {
			return
		}
		var name Name
		var changes Transformations
		var code Code
		name, changes, code, err = n.normalize(raw)
		if err != nil {
			return
		}
		if err = ctx.Err(); err != nil {
			return
		}
		o := Occurrence{Index: i, Candidate: -1, Changes: changes, Code: code}
		if code != "" {
			if !r.diagnostic("Domains", i, code, raw, n.limits.RetainedTextBytes) {
				r.diagnostic("Domains", i, OutputBytes, "", n.limits.RetainedTextBytes)
				break
			}
			r.Occurrences = append(r.Occurrences, o)
			r.Coverage.Candidates.Examined++
			if category(code) == Limit {
				r.Coverage.Candidates.Limited++
			} else {
				r.Coverage.Candidates.Invalid++
			}
			continue
		}
		ci, exists := keys[name.Key]
		cost := len(raw)
		if !exists {
			cost += len(name.Key.ASCII) + len(name.Unicode)
		}
		if !r.reserve(cost, n.limits.RetainedTextBytes) {
			r.diagnostic("Domains", i, OutputBytes, "", n.limits.RetainedTextBytes)
			break
		}
		if !exists {
			ci = len(r.Candidates)
			name = ownName(name)
			keys[name.Key] = ci
			r.Candidates = append(r.Candidates, Candidate{Name: name})
		} else {
			r.Coverage.Consolidated++
		}
		o.Candidate, o.Raw = ci, strings.Clone(raw)
		oi := len(r.Occurrences)
		r.Occurrences = append(r.Occurrences, o)
		r.Candidates[ci].Occurrences = append(r.Candidates[ci].Occurrences, oi)
		rawOccurrences[o.Raw] = append(rawOccurrences[o.Raw], oi)
		r.Coverage.Candidates.Examined++
		r.Coverage.Candidates.Valid++
	}
	// Continue metadata even if candidate output stopped: preserve useful
	// provenance for prior complete candidates, subject to the same budget.
	metadataRemaining := n.limits.MetadataBytes
	if len(e.DNSNames) > n.limits.SANEntries {
		r.diagnostic("DNSNames", -1, MetadataCount, "", n.limits.RetainedTextBytes)
	} else if !fitsBytes(e.DNSNames, nil, metadataRemaining) {
		r.diagnostic("DNSNames", -1, MetadataBytes, "", n.limits.RetainedTextBytes)
	} else {
		for _, s := range e.DNSNames {
			metadataRemaining -= len(s)
		}
		err = n.metadata(ctx, &r, "DNSNames", e.DNSNames, &r.Coverage.SAN, keys, rawOccurrences)
		if err != nil {
			return
		}
	}
	if e.CommonName != nil {
		if len(*e.CommonName) > metadataRemaining {
			r.diagnostic("CommonName", -1, MetadataBytes, "", n.limits.RetainedTextBytes)
		} else {
			err = n.metadata(ctx, &r, "CommonName", []string{*e.CommonName}, &r.Coverage.CN, keys, rawOccurrences)
			if err != nil {
				return
			}
		}
	}
	err = ctx.Err()
	return
}

func metadataCoverage(present bool, count int) MetadataCoverage {
	return MetadataCoverage{Present: present, Counts: Counts{Input: count}, Complete: count == 0}
}

func (n *Normalizer) metadata(ctx context.Context, r *Result, field string, values []string, coverage *MetadataCoverage, keys map[Key]int, rawOccurrences map[string][]int) error {
	// Match flags are filled once per distinct raw metadata spelling, keeping
	// repeated SANs plus repeated candidates linear rather than quadratic.
	exactSeen := make(map[string]bool)
	for i, raw := range values {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, changes, code, err := n.normalize(raw)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		m := Metadata{Field: field, Index: i, Changes: changes, Code: code}
		ci, linked := keys[name.Key]
		if code != "" {
			if !r.diagnostic(field, i, code, raw, n.limits.RetainedTextBytes) {
				r.diagnostic(field, i, OutputBytes, "", n.limits.RetainedTextBytes)
				return nil
			}
			if category(code) == Limit {
				coverage.Counts.Limited++
			} else {
				coverage.Counts.Invalid++
			}
		} else {
			cost := len(raw) + len(name.Key.ASCII) + len(name.Unicode)
			if linked {
				cost = len(raw)
			}
			if !r.reserve(cost, n.limits.RetainedTextBytes) {
				r.diagnostic(field, i, OutputBytes, "", n.limits.RetainedTextBytes)
				return nil
			}
			m.Raw = strings.Clone(raw)
			if linked {
				name = r.Candidates[ci].Name
				name.ASCIILabels = append([]string(nil), name.ASCIILabels...)
				name.UnicodeLabels = append([]string(nil), name.UnicodeLabels...)
				name.Suffix.Subdomains = append([]string(nil), name.Suffix.Subdomains...)
			} else {
				name = ownName(name)
			}
			m.Name = &name
			coverage.Counts.Valid++
			if linked {
				indices := rawOccurrences[raw]
				r.Candidates[ci].Sources = append(r.Candidates[ci].Sources, SourceEvidence{Metadata: len(r.Metadata), Exact: len(indices) > 0})
				if !exactSeen[raw] {
					for _, oi := range indices {
						if field == "DNSNames" {
							r.Occurrences[oi].ExactSAN = true
						} else {
							r.Occurrences[oi].ExactCN = true
						}
					}
					exactSeen[m.Raw] = true
				}
			}
		}
		r.Metadata = append(r.Metadata, m)
		coverage.Counts.Examined++
	}
	coverage.Complete = coverage.Counts.Limited == 0
	return nil
}
