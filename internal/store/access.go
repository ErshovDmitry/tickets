package store

// WHY: package-level hook (same idiom as readDir in scan.go) lets failure-path tests inject probe outcomes without chmod tricks.
var accessCheck = platformAccessCheck

// WHY: fail-closed — an unreadable source must never reach the index, and any failure of the probe itself, not only a permission denial, counts as unreadable (plan/mvp/01-mode-l/04-behavior.md, п. 6; приёмка 34).
func SourceReadable(path string) bool {
	readable, err := accessCheck(path)
	return err == nil && readable
}
