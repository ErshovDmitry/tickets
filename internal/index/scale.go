package index

const ScaleWarnThreshold = 10000

func ExceedsScale(s *Snapshot) bool {
	return s != nil && len(s.Records) > ScaleWarnThreshold
}
