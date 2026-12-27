package index

// SyncResult reports the snapshot handed to the caller together with the
// index state observed before reconciliation and any non-fatal index failures.
type SyncResult struct {
	Snapshot   *Snapshot
	Build      BuildResult
	State      State
	ReadOnly   bool
	DirectScan bool
	LoadErr    error
	WriteErr   error
}

// WHY: replaceable seams keep Sync tests independent of host permissions and let them observe Save calls.
var (
	syncWritable = statusWritable
	syncSave     = Save
)

// Sync reconciles or rebuilds the index and writes it once when allowed and needed.
// Index failures never abort the caller: the fresh direct scan is always returned.
func Sync(dir string, allowWrite bool) SyncResult {
	writable, probeErr := syncWritable(dir)
	loaded, state, loadErr := Load(dir)
	if loadErr == nil {
		loadErr = probeErr
	}
	res := SyncResult{State: state, LoadErr: loadErr}
	if state == StateOK {
		res.Build = Reconcile(loaded, dir)
	} else {
		res.Build = Build(dir)
	}
	res.Snapshot = res.Build.Snapshot
	res.ReadOnly = probeErr == nil && !writable
	if allowWrite && probeErr == nil && writable && (state != StateOK || res.Build.Pending > 0) {
		res.WriteErr = syncSave(dir, res.Snapshot, res.Build.Sources)
	}
	unwritten := !allowWrite && (state != StateOK || res.Build.Pending > 0)
	res.DirectScan = probeErr != nil || loadErr != nil || res.ReadOnly || res.WriteErr != nil || unwritten
	return res
}
