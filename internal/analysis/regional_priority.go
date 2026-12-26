package analysis

// RegionalPriority ranks the next verification, never an inferred root cause.
// Scope and authorization failures must be resolved before comparing evidence.
func RegionalPriority(checks []RegionalCheck) (RegionalCheck, bool) {
	rank := func(v RegionalCheck) int {
		switch v.State {
		case "scope_mismatch", "invalid_response":
			return 1
		case "unauthorized", "forbidden", "configuration":
			return 2
		case "image_pull_failed", "digest_mismatch":
			return 3
		case "unhealthy", "not_ready", "failed":
			return 4
		case "ok":
			return 100
		default:
			return 5
		}
	}
	var best RegionalCheck
	score := 100
	for _, v := range checks {
		if n := rank(v); n < score {
			best, score = v, n
		}
	}
	return best, score < 100
}
