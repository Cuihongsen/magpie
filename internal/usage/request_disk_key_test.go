package usage

import "testing"

// rowSourceKey is requestDiskBinary as of the last change that meant to
// re-key requests-v1.bin. A byte changed in a rowSource file, or a new
// call cache version, gives the file a new name, and every user's next
// start reads every call shard again: on a long history ~14 s of CPU and
// ~2.6 GB of allocations. e8e3a3eb2 (11-27), a610e77382 (12-06) and
// 570cf7fa7c (12-08) each did it for a small saving, and none of their
// bodies said so. Media calls priced by what they made (tmr11235 on X,
// 12-13) moved it on purpose: the sums that skipped a call of no tokens
// are in these files, and media_billing.go joins the read. The upstream
// changes of 12-17 (served.go and the session files) moved it again,
// v0.1.6760's agy=3 (callParseVersions) moved it once more, v0.1.6883's
// usage and ledger edits moved it again, v0.1.6922's request_page.go
// sums moved it once more, v0.1.6998's served.go agy-gemini edits moved
// it again, and v0.1.7055's agy=4 (agy's level read as the call's effort)
// moved it on purpose: agy calls cached with the level in their model are
// read again; the key here is over this tree's rowSource files as they
// stand.
const rowSourceKey = "source c7f4b6f162e3bcd9725bb9a83b6872f8f849d0d06beab73a1afd704290aae5c5"

// When this is red, the change touched a file in rowSource's go:embed.
// Move the change out of it if it can live elsewhere (log_index.go and
// probes.go are logSource, a cheap re-read). If it can't, say in the
// commit body that every user's call shards are read again on upgrade,
// and set rowSourceKey to the key this prints.
func TestRowSourceKeyMovesOnPurpose(t *testing.T) {
	if got := requestDiskBinary(); got != rowSourceKey {
		t.Fatalf("requests-v1.bin is keyed anew, so every user reads every call shard again on upgrade.\n"+
			"Keep the change out of rowSource's files, or say so in the commit body and set rowSourceKey = %q", got)
	}
}
