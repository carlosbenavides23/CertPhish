package detection

import (
	"errors"
	"net/netip"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// Normalizer is immutable after construction. Each call holds event-local state.
// The zero value is invalid; use NewNormalizer.
type Normalizer struct {
	profile *idna.Profile
	limits  Limits
}

func NewNormalizer() *Normalizer {
	return &Normalizer{
		profile: idna.New(idna.MapForLookup(), idna.Transitional(false),
			idna.StrictDomainName(true), idna.ValidateLabels(true),
			idna.CheckHyphens(true), idna.CheckJoiners(true), idna.BidiRule(),
			idna.VerifyDNSLength(true), idna.RemoveLeadingDots(false)),
		limits: provisionalLimits(),
	}
}

func (n *Normalizer) Versions() Versions {
	return Versions{Policy: "normalization-v1", Limits: "provisional-v1",
		Profile: "uts46-nontransitional-std3-labels-hyphens-joiners-bidi-length-no-leading-dot-removal",
		XNet:    "v0.52.0", XText: "v0.35.0", IDNAUnicode: idna.UnicodeVersion,
		NormalizationUnicode: "15.0.0", PSL: publicsuffix.List.String()}
}

func separators(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u3002', '\uff0e', '\uff61':
			return '.'
		}
		return r
	}, s)
}

func addressLike(s string) bool {
	if _, err := netip.ParseAddr(strings.TrimSuffix(s, ".")); err == nil {
		return true
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		if _, err := netip.ParseAddr(s[1 : len(s)-1]); err == nil {
			return true
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

func emptyLabel(s string) bool {
	return s == "" || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") || strings.Contains(s, "..")
}

func asciiChecks(s string, wildcard bool) Code {
	if emptyLabel(s) {
		return EmptyLabel
	}
	length := len(s)
	if wildcard {
		length += 2
	}
	if length > 253 {
		return DNSLength
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) > 63 {
			return DNSLength
		}
		for _, c := range label {
			if c > 127 {
				continue
			} // Unicode is validated by IDNA before final ASCII check.
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return BadASCII
			}
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			if !strings.HasPrefix(strings.ToLower(label), "xn--") {
				return BadASCII
			}
		}
	}
	return ""
}

// normalize never returns a partially converted identity. Code describes input
// outcomes; error is reserved for an internal invariant failure.
func (n *Normalizer) normalize(raw string) (Name, Transformations, Code, error) {
	var out Name
	var changes Transformations
	fail := func(c Code) (Name, Transformations, Code, error) { return Name{}, changes, c, nil }
	if len(raw) > n.limits.InputBytes {
		return fail(InputLength)
	}
	if !utf8.ValidString(raw) {
		return fail(BadUTF8)
	}
	for _, c := range raw {
		if c > 127 {
			changes.NonASCII = true
		}
		if unicode.IsControl(c) || unicode.IsSpace(c) {
			return fail(ControlOrSpace)
		}
	}
	if addressLike(raw) {
		return fail(Address)
	}
	if strings.ContainsAny(raw, ":/@\\%?#[]") {
		return fail(NotDNS)
	}
	s := separators(raw)
	changes.AlternateSeparator = s != raw
	if strings.HasPrefix(s, "*.") {
		out.Key.Wildcard = true
		s = s[2:]
	}
	if strings.Contains(s, "*") || strings.ContainsRune(s, '\uff0a') {
		return fail(BadWildcard)
	}
	if strings.HasSuffix(s, ".") {
		changes.RootDotRemoved = true
		s = s[:len(s)-1]
	}
	if emptyLabel(s) {
		return fail(EmptyLabel)
	}
	if addressLike(s) {
		return fail(Address)
	}
	// Preflight only ASCII labels. UTF-8 byte lengths before IDNA are not DNS lengths.
	for _, label := range strings.Split(s, ".") {
		if strings.HasPrefix(strings.ToLower(label), "xn--") {
			changes.ACE = true
		}
		if isASCII(label) {
			if code := asciiChecks(label, false); code != "" {
				return fail(code)
			}
		}
	}
	a, err := n.profile.ToASCII(s)
	if err != nil {
		if changes.ACE {
			return fail(BadACE)
		}
		// A failed conversion may still explain a length violation. Inspect
		// its partial output only for diagnostics, never as an identity.
		if isASCII(a) && asciiChecks(a, out.Key.Wildcard) == DNSLength {
			return fail(DNSLength)
		}
		return fail(BadIDNA)
	}
	a = strings.ToLower(a)
	if !isASCII(a) {
		return Name{}, changes, "", errors.New("normalization: IDNA returned non-ASCII identity")
	}
	if code := asciiChecks(a, out.Key.Wildcard); code != "" {
		return fail(code)
	}
	if addressLike(a) {
		return fail(Address)
	}
	// Validate each original A-label. In particular reject ASCII-only decodings
	// (GO-2026-5026 in the pinned library), even if conversion returned no error.
	for _, label := range strings.Split(s, ".") {
		if !strings.HasPrefix(strings.ToLower(label), "xn--") {
			continue
		}
		u, e := n.profile.ToUnicode(label)
		if e != nil || isASCII(u) {
			return fail(BadACE)
		}
		back, e := n.profile.ToASCII(u)
		if e != nil || strings.ToLower(label) != back {
			return fail(BadACE)
		}
	}
	u, err := n.profile.ToUnicode(a)
	if err != nil {
		return Name{}, changes, "", errors.New("normalization: canonical identity did not decode")
	}
	back, err := n.profile.ToASCII(u)
	if err != nil || back != a {
		return Name{}, changes, "", errors.New("normalization: canonical identity failed round trip")
	}
	changes.IDNAMapped = a != lowerASCII(s)
	out.Key.ASCII, out.Unicode = a, u
	out.ASCIILabels, out.UnicodeLabels = strings.Split(a, "."), strings.Split(u, ".")
	out.Suffix.PublicSuffix, out.Suffix.ICANN = publicsuffix.PublicSuffix(a)
	if reg, e := publicsuffix.EffectiveTLDPlusOne(a); e == nil {
		out.Suffix.Registrable = reg
		if a != reg {
			out.Suffix.Subdomains = strings.Split(strings.TrimSuffix(a, "."+reg), ".")
		}
	}
	return out, changes, "", nil
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// ownName detaches substrings from conversion/input allocations. Label/suffix
// strings may share these owned backing strings, and are counted only once.
func ownName(v Name) Name {
	v.Key.ASCII, v.Unicode = strings.Clone(v.Key.ASCII), strings.Clone(v.Unicode)
	v.ASCIILabels, v.UnicodeLabels = strings.Split(v.Key.ASCII, "."), strings.Split(v.Unicode, ".")
	suffixLen, regLen := len(v.Suffix.PublicSuffix), len(v.Suffix.Registrable)
	v.Suffix.PublicSuffix = v.Key.ASCII[len(v.Key.ASCII)-suffixLen:]
	if regLen > 0 {
		v.Suffix.Registrable = v.Key.ASCII[len(v.Key.ASCII)-regLen:]
		v.Suffix.Subdomains = nil
		if len(v.Key.ASCII) > regLen {
			v.Suffix.Subdomains = strings.Split(v.Key.ASCII[:len(v.Key.ASCII)-regLen-1], ".")
		}
	}
	return v
}
