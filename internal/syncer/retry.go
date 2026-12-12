package syncer

// RetryPlan carries forward only unfinished writes from an already-confirmed
// plan. Source and target digests are immutable; conflict reports and skips
// never turn into writes merely because a retry was requested.
func RetryPlan(original Plan, results []Result) Plan {
	retry := Plan{Config: original.Config}
	for i, e := range original.Entries {
		if e.Action != "copy" && e.Action != "overwrite" {
			continue
		}
		if i < len(results) {
			r := results[i]
			if r.Entry != e {
				continue
			}
			if r.Status != "failed" && r.Status != "cancelled" {
				continue
			}
		}
		retry.Entries = append(retry.Entries, e)
	}
	return retry
}
