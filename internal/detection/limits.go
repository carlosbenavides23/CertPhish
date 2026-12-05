package detection

// Limits are provisional safety ceilings, not measured coverage guarantees.
// There are intentionally no CLI/YAML controls or public custom-policy API yet.
type Limits struct {
	Candidates, SANEntries, InputBytes, CandidateBytes, MetadataBytes, RetainedTextBytes int
}

func provisionalLimits() Limits {
	return Limits{4096, 4096, 4 << 10, 4 << 20, 4 << 20, 8 << 20}
}

// fitsBytes avoids summation overflow and inspects lengths without copying data.
func fitsBytes(values []string, extra *string, max int) bool {
	used := 0
	for _, s := range values {
		if len(s) > max-used {
			return false
		}
		used += len(s)
	}
	return extra == nil || len(*extra) <= max-used
}

func (r *Result) reserve(n, max int) bool {
	if n > max-r.Coverage.RetainedTextBytes {
		return false
	}
	r.Coverage.RetainedTextBytes += n
	return true
}
