package detection

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/carlosbenavides23/CertPhish/internal/event"
)

func TestNames(t *testing.T) {
	n := NewNormalizer()
	cases := []struct{ raw, want, u string }{
		{"EXAMPLE.COM.", "example.com", "example.com"}, {"bücher.de", "xn--bcher-kva.de", "bücher.de"},
		{"XN--BCHER-KVA.de", "xn--bcher-kva.de", "bücher.de"}, {"faß.de", "xn--fa-hia.de", "faß.de"},
		{"fass.de", "fass.de", "fass.de"}, {"😀.com", "xn--e28h.com", "😀.com"}, {"e\u0301.com", "xn--9ca.com", "é.com"},
		{"ＥＸＡＭＰＬＥ。ＣＯＭ", "example.com", "example.com"}, {"exam\u00adple.com", "example.com", "example.com"},
		{"*.EXAMPLE.com.", "*.example.com", "example.com"}, {"*。bücher.de", "*.xn--bcher-kva.de", "bücher.de"},
		{"localhost", "localhost", "localhost"}, {"123", "123", "123"}, {"com", "com", "com"}, {"*.com", "*.com", "com"},
		{"а.com", "xn--80a.com", "а.com"}, {"مثال.com", "xn--mgbh0fb.com", "مثال.com"},
		// Virama before ZWJ is a positive ContextJ control (Unicode 15 IDNA data).
		{"क्\u200dष.com", "xn--11b2ezcw70k.com", "क्\u200dष.com"},
	}
	for _, tt := range cases {
		t.Run(tt.raw, func(t *testing.T) {
			v, _, code, err := n.normalize(tt.raw)
			if code != "" || err != nil {
				t.Fatalf("rejected: %s %v", code, err)
			}
			if v.Key.String() != tt.want || v.Unicode != tt.u {
				t.Fatalf("got %q %q", v.Key.String(), v.Unicode)
			}
			again, _, code, err := n.normalize(v.Key.String())
			if code != "" || err != nil || !reflect.DeepEqual(v, again) {
				t.Fatalf("not idempotent: %+v %s %v", again, code, err)
			}
		})
	}
	invalid := []struct {
		raw  string
		code Code
	}{
		{"", EmptyLabel}, {".", EmptyLabel}, {"example.com..", EmptyLabel}, {".example.com", EmptyLabel}, {"a..com", EmptyLabel},
		{" example.com", ControlOrSpace}, {"a\x00.com", ControlOrSpace}, {"a\t.com", ControlOrSpace}, {"\xff.com", BadUTF8},
		{"https://example.com", NotDNS}, {"a@example.com", NotDNS}, {"example.com:443", NotDNS}, {"example.com/path", NotDNS}, {"%65xample.com", NotDNS},
		{"192.0.2.1", Address}, {"2001:db8::1", Address}, {"[::1]", Address}, {"fe80::1%eth0", Address}, {"001.002.003.004", Address}, {"999.1.1.1", Address},
		{"１９２。０。２。１", Address}, {"_sip._tcp.example.com", BadASCII}, {"-a.com", BadASCII}, {"a-.com", BadASCII}, {"ab--cd.com", BadIDNA},
		{"xn--.com", BadACE}, {"xn--a.com", BadACE}, {"xn--example-.com", BadACE},
		{"\u0301a.com", BadIDNA}, {"a\u200d.com", BadIDNA}, {"a\u202e.com", BadIDNA},
		{"*", BadWildcard}, {"foo*.com", BadWildcard}, {"a.*.com", BadWildcard}, {"*.*.com", BadWildcard}, {"＊.example.com", BadWildcard},
		{strings.Repeat("a", 64) + ".com", DNSLength}, {strings.Repeat("é", 60) + ".com", DNSLength}, {strings.Repeat("a", 4097), InputLength},
	}
	for _, tt := range invalid {
		t.Run(tt.raw, func(t *testing.T) {
			v, _, code, err := n.normalize(tt.raw)
			if code != tt.code || err != nil || v.Key.ASCII != "" {
				t.Fatalf("want %s, got %s %v %+v", tt.code, code, err, v)
			}
		})
	}
}

func TestDNSLengthsAndMappings(t *testing.T) {
	n := NewNormalizer()
	max := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	for _, s := range []string{strings.Repeat("a", 63) + ".com", max, "*." + max[:len(max)-2]} {
		_, _, c, e := n.normalize(s)
		if c != "" || e != nil {
			t.Fatalf("valid length %d: %s %v", len(s), c, e)
		}
	}
	for _, s := range []string{max + "d", "*." + max} {
		_, _, c, e := n.normalize(s)
		if c == "" || e != nil {
			t.Fatalf("accepted overlength %s %v", c, e)
		}
	}
	_, ch, _, _ := n.normalize("*。ＥＸＡＭＰＬＥ.com.")
	if !ch.NonASCII || !ch.RootDotRemoved || !ch.AlternateSeparator || !ch.IDNAMapped {
		t.Fatal(ch)
	}
	_, ch, _, _ = n.normalize("EXAMPLE.com.")
	if ch.IDNAMapped {
		t.Fatal("ASCII case/root change is not IDNA mapping")
	}
	// Valid encoded size must not be rejected using Unicode input byte length.
	_, _, code, err := n.normalize(strings.Repeat("é", 30) + ".com")
	if code != "" || err != nil {
		t.Fatal(code, err)
	}
}

func TestPSL(t *testing.T) {
	n := NewNormalizer()
	for _, tt := range []struct {
		s, suffix, reg, sub string
		icann               bool
	}{
		{"www.example.co.uk", "co.uk", "example.co.uk", "www", true},
		{"a.github.io", "github.io", "a.github.io", "", false}, {"b.github.io", "github.io", "b.github.io", "", false},
		{"www.city.kawasaki.jp", "kawasaki.jp", "city.kawasaki.jp", "www", true},
		{"a.b.ck", "b.ck", "a.b.ck", "", true}, {"com", "com", "", "", true},
		{"co.uk", "co.uk", "", "", true}, {"github.io", "github.io", "", "", false},
		{"localhost", "localhost", "", "", false}, {"*.com", "com", "", "", true},
		{"foo.not-a-real-tld", "not-a-real-tld", "foo.not-a-real-tld", "", false},
	} {
		v, _, c, e := n.normalize(tt.s)
		s := v.Suffix
		if c != "" || e != nil || s.PublicSuffix != tt.suffix || s.Registrable != tt.reg || strings.Join(s.Subdomains, ".") != tt.sub || s.ICANN != tt.icann {
			t.Fatalf("%s: %+v %s %v", tt.s, s, c, e)
		}
	}
}

func ptr(s string) *string { return &s }
func run(t *testing.T, n *Normalizer, e event.Event) Result {
	t.Helper()
	r, err := n.NormalizeEvent(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestProvenance(t *testing.T) {
	e := event.Event{Domains: []string{"EXAMPLE.com", "example.com.", "*.example.com", "orphan.com", "bad..com"}, DNSNames: []string{"EXAMPLE.com", "EXAMPLE.com", "xn--bcher-kva.de", "bad..com"}, CommonName: ptr("example.com.")}
	n := NewNormalizer()
	r := run(t, n, e)
	if len(r.Candidates) != 3 || len(r.Occurrences) != 5 || r.Coverage.Consolidated != 1 || !r.Coverage.Complete {
		t.Fatalf("%+v", r)
	}
	if !r.Occurrences[0].ExactSAN || r.Occurrences[0].ExactCN || r.Occurrences[1].ExactSAN || !r.Occurrences[1].ExactCN {
		t.Fatal(r.Occurrences)
	}
	if len(r.Candidates[0].Sources) != 3 || !r.Candidates[0].Sources[0].Exact || len(r.Candidates[2].Sources) != 0 {
		t.Fatal(r.Candidates)
	}
	equivalent := run(t, n, event.Event{Domains: []string{"EXAMPLE.com"}, DNSNames: []string{"EXAMPLE.com"}, CommonName: ptr("example.com.")})
	if equivalent.Candidates[0].Sources[1].Exact || equivalent.Occurrences[0].ExactCN {
		t.Fatal(equivalent)
	}
	for i := 0; i < 4; i++ {
		if !reflect.DeepEqual(r, run(t, n, e)) {
			t.Fatal("nondeterministic result")
		}
	}
	// An excluded CN and even a valid metadata-only SAN do not admit candidates.
	excluded := run(t, n, event.Event{Domains: []string{"san.com"}, DNSNames: []string{"san.com", "other.com"}, CommonName: ptr("excluded.com")})
	if len(excluded.Candidates) != 1 || len(excluded.Metadata) != 3 {
		t.Fatal(excluded)
	}
	for _, tc := range []struct {
		e       event.Event
		out     string
		present bool
	}{
		{event.Event{}, "empty_admitted_set", false},
		{event.Event{DNSNames: []string{}, CommonName: ptr("")}, "empty_admitted_set", true},
		{event.Event{Domains: []string{"bad..com"}}, "no_valid_candidates", false},
	} {
		v := run(t, n, tc.e)
		if v.Coverage.Outcome != tc.out || v.Coverage.SAN.Present != tc.present {
			t.Fatal(v)
		}
	}
}

func TestOwnedData(t *testing.T) {
	// Deliberately use a substring of a large backing string to verify detachment.
	backing := strings.Repeat("x", 1<<20) + "EXAMPLE.com"
	raw := backing[len(backing)-11:]
	e := event.Event{Domains: []string{raw}, DNSNames: []string{raw}, CommonName: ptr(raw), Identity: &event.Identity{SHA256: "hash", Scope: "certificate_der"}}
	r := run(t, NewNormalizer(), e)
	if unsafe.StringData(r.Occurrences[0].Raw) == unsafe.StringData(raw) || unsafe.StringData(r.Metadata[0].Raw) == unsafe.StringData(raw) {
		t.Fatal("retained input backing string")
	}
	e.Domains[0] = "changed"
	e.DNSNames[0] = "changed"
	*e.CommonName = "changed"
	e.Identity.Scope = "changed"
	if r.Occurrences[0].Raw != "EXAMPLE.com" || r.Metadata[0].Raw != "EXAMPLE.com" || r.Identity.Scope != "certificate_der" {
		t.Fatal("input aliases result")
	}
	r.Metadata[0].Name.ASCIILabels[0] = "changed"
	if r.Candidates[0].Name.ASCIILabels[0] != "example" {
		t.Fatal("mutable metadata name aliases candidate")
	}
}

func TestLimits(t *testing.T) {
	n := NewNormalizer()
	for _, count := range []int{4095, 4096, 4097} {
		e := event.Event{Domains: make([]string, count)}
		for i := range e.Domains {
			e.Domains[i] = "a.com"
		}
		r := run(t, n, e)
		if count > 4096 {
			if r.Coverage.Candidates.Examined != 0 || r.Coverage.Complete || r.Diagnostics[0].Code != CandidateCount {
				t.Fatal(r.Coverage)
			}
		} else if !r.Coverage.Complete || r.Coverage.Candidates.Valid != count {
			t.Fatal(r.Coverage)
		}
	}
	// Private policy reductions exercise exact boundaries without giant fixtures.
	for _, delta := range []int{-1, 0, 1} {
		local := NewNormalizer()
		local.limits.CandidateBytes = 10
		r := run(t, local, event.Event{Domains: []string{strings.Repeat("a", 10+delta)}})
		if delta > 0 {
			if r.Coverage.Candidates.Examined != 0 || r.Diagnostics[0].Code != CandidateBytes {
				t.Fatal(r)
			}
		} else if !r.Coverage.Complete {
			t.Fatal(r)
		}
	}
	r := run(t, n, event.Event{Domains: []string{strings.Repeat("a", 4097), "a.com"}})
	if r.Coverage.Candidates.Limited != 1 || r.Coverage.Complete || len(r.Candidates) != 1 {
		t.Fatal(r.Coverage)
	}
	local := NewNormalizer()
	local.limits.SANEntries = 1
	r = run(t, local, event.Event{Domains: []string{"a.com"}, DNSNames: []string{"a.com", "b.com"}, CommonName: ptr("a.com")})
	if r.Coverage.SAN.Complete || r.Coverage.SAN.Counts.Skipped != 2 || !r.Coverage.CN.Complete || !r.Occurrences[0].ExactCN {
		t.Fatal(r)
	}
	local = NewNormalizer()
	local.limits.MetadataBytes = 5
	r = run(t, local, event.Event{Domains: []string{"a.com"}, DNSNames: []string{"a.com"}, CommonName: ptr("a.com")})
	if !r.Coverage.SAN.Complete || r.Coverage.CN.Complete || r.Diagnostics[0].Code != MetadataBytes {
		t.Fatal(r)
	}
	local = NewNormalizer()
	local.limits.MetadataBytes = 5
	r = run(t, local, event.Event{Domains: []string{"a.com"}, DNSNames: []string{"long.com"}, CommonName: ptr("a.com")})
	if r.Coverage.SAN.Complete || !r.Coverage.CN.Complete {
		t.Fatal(r)
	}
	for _, budget := range []int{14, 15, 16} {
		local = NewNormalizer()
		local.limits.RetainedTextBytes = budget
		r = run(t, local, event.Event{Domains: []string{"a.com", "b.com"}})
		expected := 0
		if budget >= 15 {
			expected = 1
		}
		if len(r.Candidates) != expected || r.Coverage.Complete || r.Coverage.RetainedTextBytes > budget {
			t.Fatal(r)
		}
	}
	local = NewNormalizer()
	local.limits.RetainedTextBytes = 1
	r = run(t, local, event.Event{Domains: []string{"\xff"}})
	if len(r.Occurrences) != 0 || r.Coverage.Candidates.Skipped != 1 || r.Diagnostics[0].Code != OutputBytes {
		t.Fatal(r)
	}
}

// A deterministic context simulates cancellation at multiple work boundaries
// without timing races or introducing production hooks/concurrency.
type stepContext struct {
	context.Context
	calls, at int
}

func (c *stepContext) Err() error {
	c.calls++
	if c.calls >= c.at {
		return context.Canceled
	}
	return nil
}
func TestCancellation(t *testing.T) {
	n := NewNormalizer()
	e := event.Event{Domains: []string{"a.com", "b.com"}, DNSNames: []string{"a.com", "b.com"}, CommonName: ptr("a.com")}
	for at := 1; at <= 12; at++ {
		c := &stepContext{Context: context.Background(), at: at}
		r, err := n.NormalizeEvent(c, e)
		if err != context.Canceled || r.Coverage.Complete || r.Coverage.Outcome != "incomplete" {
			t.Fatalf("step %d: %+v %v", at, r.Coverage, err)
		}
	}
	if _, err := (&Normalizer{}).NormalizeEvent(context.Background(), e); err == nil {
		t.Fatal("zero normalizer accepted")
	}
}

func FuzzNormalization(f *testing.F) {
	for _, s := range []string{"example.com", "EXAMPLE.COM.", "bücher.de", "*.example.com", "xn--example-.com", "a\u200d.com", "\xff", "foo..com", "*.com", "faß.de"} {
		f.Add(s)
	}
	n := NewNormalizer()
	f.Fuzz(func(t *testing.T, s string) {
		v, _, c, err := n.normalize(s)
		if err != nil {
			t.Fatal(err)
		}
		if c != "" {
			if v.Key.ASCII != "" {
				t.Fatal("partial identity")
			}
			return
		}
		again, _, c, err := n.normalize(v.Key.String())
		if c != "" || err != nil || !reflect.DeepEqual(v, again) {
			t.Fatalf("not idempotent %q: %s %v", s, c, err)
		}
		r := run(t, n, event.Event{Domains: []string{s, v.Key.String()}, DNSNames: []string{"excluded.com"}})
		if len(r.Candidates) != 1 || len(r.Occurrences) != 2 || r.Candidates[0].Name.Key != v.Key || r.Coverage.RetainedTextBytes > n.limits.RetainedTextBytes {
			t.Fatal("admission/consolidation invariant")
		}
	})
}

func BenchmarkNormalizer(b *testing.B) {
	cases := []struct {
		name string
		e    event.Event
	}{
		{"ASCII", event.Event{Domains: []string{"www.example.com"}, DNSNames: []string{"www.example.com"}}},
		{"IDN", event.Event{Domains: []string{"bücher.de", "faß.de"}, DNSNames: []string{"xn--bcher-kva.de"}}},
		{"Duplicates", event.Event{Domains: []string{"EXAMPLE.com", "example.com.", "example.com"}, DNSNames: []string{"example.com", "example.com"}}},
	}
	multi := event.Event{}
	for i := range 100 {
		multi.Domains = append(multi.Domains, fmt.Sprintf("host%d.example.com", i))
	}
	multi.DNSNames = append([]string(nil), multi.Domains...)
	cases = append(cases, struct {
		name string
		e    event.Event
	}{"Names100", multi})
	n := NewNormalizer()
	ctx := context.Background()
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r, err := n.NormalizeEvent(ctx, tc.e)
				if err != nil || !r.Coverage.Complete {
					b.Fatal(err, r.Coverage)
				}
			}
		})
	}
}

func TestCoverageAndBudgets(t *testing.T) {
	n := NewNormalizer()
	// Production byte limits, before conversions and diagnostic allocations.
	for _, delta := range []int{-1, 0, 1} {
		values := make([]string, 1024)
		for i := range values {
			values[i] = strings.Repeat("a", 4096)
		}
		if delta < 0 {
			values[0] = values[0][:4095]
		} else if delta > 0 {
			values = append(values, "a")
		}
		r := run(t, n, event.Event{Domains: values})
		if delta > 0 {
			if r.Coverage.Candidates.Examined != 0 || r.Diagnostics[0].Code != CandidateBytes {
				t.Fatal(r.Coverage)
			}
		} else if r.Coverage.Candidates.Examined != len(values) {
			t.Fatal(r.Coverage)
		}
	}
	for _, size := range []int{4095, 4096, 4097} {
		r := run(t, n, event.Event{Domains: []string{strings.Repeat("a", size)}})
		expected := DNSLength
		if size > 4096 {
			expected = InputLength
		}
		if r.Diagnostics[0].Code != expected {
			t.Fatal(r.Diagnostics)
		}
	}
	// Metadata limits leave valid candidates intact; no invented absence/exactness.
	r := run(t, n, event.Event{Domains: []string{"a.com"}, DNSNames: []string{strings.Repeat("a", 4097)}})
	if r.Coverage.SAN.Counts.Limited != 1 || r.Coverage.SAN.Complete || r.Occurrences[0].ExactSAN || len(r.Candidates) != 1 {
		t.Fatal(r)
	}
	// A present-empty CN is examined invalid evidence, not missing metadata.
	r = run(t, n, event.Event{Domains: []string{"a.com"}, CommonName: ptr("")})
	if !r.Coverage.CN.Present || r.Coverage.CN.Counts.Invalid != 1 || !r.Coverage.CN.Complete {
		t.Fatal(r)
	}
	// Exact payload account for owned strings; immutable shared names counted once.
	r = run(t, n, event.Event{Domains: []string{"A.com", "a.com."}, DNSNames: []string{"A.com"}, CommonName: ptr("a.com.")})
	want := 5 + 6 + 5 + 5 + 5 + 6 // two occurrence raw, one ASCII/Unicode, two metadata raw
	if r.Coverage.RetainedTextBytes != want {
		t.Fatalf("payload %d != %d", r.Coverage.RetainedTextBytes, want)
	}
	local := NewNormalizer()
	local.limits.RetainedTextBytes = 15
	r = run(t, local, event.Event{Domains: []string{"a.com"}, DNSNames: []string{"a.com"}, CommonName: ptr("a.com")})
	if len(r.Candidates) != 1 || r.Coverage.SAN.Counts.Skipped != 1 || r.Coverage.CN.Counts.Skipped != 1 || r.Coverage.Complete {
		t.Fatal(r)
	}
	local = NewNormalizer()
	local.limits.RetainedTextBytes = 1
	r = run(t, local, event.Event{Index: 42, Source: event.Source{URL: "too large"}})
	if r.Coverage.Complete || r.Coverage.Outcome != "incomplete" || r.Source.URL != "" || r.Index != 42 {
		t.Fatal(r)
	}
}

func TestVersions(t *testing.T) {
	v := NewNormalizer().Versions()
	if v.XNet != "v0.52.0" || v.XText != "v0.35.0" || v.IDNAUnicode != "15.0.0" || v.NormalizationUnicode != "15.0.0" || !strings.Contains(v.PSL, "d6c92f1bbb7433e5db7b8405c25d4035fb8ff376") || v.Policy == "" || v.Limits != "provisional-v1" {
		t.Fatal(v)
	}
}

func FuzzEventProvenance(f *testing.F) {
	for _, p := range [][2]string{{"A.com", "a.com."}, {"*.a.com", "a.com"}, {"xn--example-.com", "example.com"}, {"bad..com", "valid.com"}, {"bücher.de", "xn--bcher-kva.de"}} {
		f.Add(p[0], p[1])
	}
	n := NewNormalizer()
	f.Fuzz(func(t *testing.T, raw, meta string) {
		e := event.Event{Domains: []string{raw, raw}, DNSNames: []string{meta, meta}, CommonName: &meta}
		r := run(t, n, e)
		if !reflect.DeepEqual(r, run(t, n, e)) {
			t.Fatal("nondeterministic")
		}
		for _, candidate := range r.Candidates {
			if len(candidate.Occurrences) == 0 {
				t.Fatal("metadata admitted candidate")
			}
			for _, source := range candidate.Sources {
				m := r.Metadata[source.Metadata]
				if m.Name == nil || m.Name.Key != candidate.Name.Key || source.Exact != (raw == meta) {
					t.Fatal("false provenance")
				}
			}
		}
		for _, counts := range []Counts{r.Coverage.Candidates, r.Coverage.SAN.Counts, r.Coverage.CN.Counts} {
			if counts.Input != counts.Examined+counts.Skipped || counts.Examined != counts.Valid+counts.Invalid+counts.Limited {
				t.Fatal(counts)
			}
		}
		if r.Coverage.RetainedTextBytes > n.limits.RetainedTextBytes {
			t.Fatal("budget")
		}
	})
}
