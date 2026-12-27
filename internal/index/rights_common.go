package index

type indexACE struct {
	aceType uint8
	mask    uint32
	sid     string
}

func equalIndexACEs(left, right []indexACE) bool {
	if len(left) != len(right) {
		return false
	}
	for i := 0; i < len(left); i++ {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func indexInheritanceAllowed(root []indexACE, sources [][]indexACE) bool {
	for _, aces := range sources {
		if !equalIndexACEs(root, aces) {
			return false
		}
	}
	return true
}
