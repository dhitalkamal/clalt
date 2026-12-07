package profile

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// mergeFixture is a shared home with a sessions folder and an account under
// root/accounts/work that has a real sessions folder of its own, the way every
// account made before sessions were shared looks.
func mergeFixture(t *testing.T) (root, shared, acct string) {
	t.Helper()
	root, shared = sharedFixture(t)
	mkdirT(t, filepath.Join(shared, "sessions"))
	acct = filepath.Join(root, "accounts", "work")
	linkAll(t, acct, shared)
	mkdirT(t, filepath.Join(acct, "sessions"))
	return root, shared, acct
}

func isLinkTo(t *testing.T, path, target string) bool {
	t.Helper()
	got, err := os.Readlink(path)
	return err == nil && got == target
}

func sessionBackups(t *testing.T, root string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(root, "backups", "sessions", "work"))
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestSyncLinksTheSessionsFolderOfANewAccountToTheSharedOne(t *testing.T) {
	root, shared := sharedFixture(t)
	mkdirT(t, filepath.Join(shared, "sessions"))
	acct := filepath.Join(root, "accounts", "work")

	rep := mustSync(t, acct, shared)

	if !isLinkTo(t, filepath.Join(acct, "sessions"), filepath.Join(shared, "sessions")) || !rep.Complete() {
		t.Errorf("sessions is not linked, report = %+v", rep)
	}
}

func TestPlanMergesARealSessionsFolderInsteadOfKeepingIt(t *testing.T) {
	_, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")

	got := stepMap(mustPlan(t, acct, shared))

	if st := got["sessions"]; st.Action != Merge || st.Source != filepath.Join(shared, "sessions") || st.Why == "" {
		t.Errorf("sessions step = %+v, want Merge into the shared folder", st)
	}
}

func TestSyncMovesTheRecordsOfARealSessionsFolderIntoTheSharedOneAndLinksIt(t *testing.T) {
	root, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")
	writeT(t, filepath.Join(acct, "sessions", "100."+strings.Repeat("a", 64)+".key"), "token")
	writeT(t, filepath.Join(shared, "sessions", "200.json"), "theirs")

	rep := mustSync(t, acct, shared)

	if !isLinkTo(t, filepath.Join(acct, "sessions"), filepath.Join(shared, "sessions")) {
		t.Fatal("sessions is not a link to the shared folder")
	}
	want := map[string]string{"100.json": "mine", "100." + strings.Repeat("a", 64) + ".key": "token", "200.json": "theirs"}
	for name, body := range want {
		if got := readT(t, filepath.Join(shared, "sessions", name)); got != body {
			t.Errorf("%s holds %q, want %q", name, got, body)
		}
	}
	if !reflect.DeepEqual(rep.Linked, []string{"sessions"}) || !rep.Complete() || len(sessionBackups(t, root)) != 0 {
		t.Errorf("report = %+v, backups %v", rep, sessionBackups(t, root))
	}
	if left, _ := filepath.Glob(filepath.Join(acct, "sessions.*")); len(left) != 0 {
		t.Errorf("left behind %v", left)
	}
}

func TestSyncKeepsTheNewerRecordAndBacksUpTheOlderWhenBothFoldersHoldTheName(t *testing.T) {
	root, shared, acct := mergeFixture(t)
	mine := filepath.Join(acct, "sessions", "100.json")
	theirs := filepath.Join(shared, "sessions", "100.json")
	writeT(t, mine, "mine")
	writeT(t, theirs, "theirs")
	setAge(t, theirs, time.Hour)

	rep := mustSync(t, acct, shared)

	if got := readT(t, theirs); got != "mine" || !rep.Complete() {
		t.Errorf("shared record holds %q, report %+v; want the newer one", got, rep)
	}
	backups := sessionBackups(t, root)
	if len(backups) != 1 || !strings.HasPrefix(backups[0], "100.json.") ||
		readT(t, filepath.Join(root, "backups", "sessions", "work", backups[0])) != "theirs" {
		t.Errorf("backups = %v, want the older record kept", backups)
	}
}

func TestSyncKeepsTheSharedRecordWhenTheAccountsCopyIsOlder(t *testing.T) {
	root, shared, acct := mergeFixture(t)
	mine := filepath.Join(acct, "sessions", "100.json")
	theirs := filepath.Join(shared, "sessions", "100.json")
	writeT(t, mine, "mine")
	writeT(t, theirs, "theirs")
	setAge(t, mine, time.Hour)

	mustSync(t, acct, shared)

	backups := sessionBackups(t, root)
	if got := readT(t, theirs); got != "theirs" || len(backups) != 1 ||
		readT(t, filepath.Join(root, "backups", "sessions", "work", backups[0])) != "mine" {
		t.Errorf("shared holds %q, backups %v; want shared kept and the account's backed up", got, backups)
	}
}

func TestSyncLeavesTheSessionsFolderWhenANameClashesWithAFolder(t *testing.T) {
	_, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "odd", "x"), "mine")
	writeT(t, filepath.Join(shared, "sessions", "odd"), "theirs")

	rep, err := Sync(acct, shared)

	if err != nil || len(rep.Errors) != 1 || rep.Errors[0].Name != "sessions" {
		t.Fatalf("Sync = %+v, %v; want one error for sessions", rep, err)
	}
	if fi, err := os.Lstat(filepath.Join(acct, "sessions")); err != nil || !fi.IsDir() || readT(t, filepath.Join(acct, "sessions", "odd", "x")) != "mine" {
		t.Error("the account's sessions folder was not left as it was")
	}
	if readT(t, filepath.Join(shared, "sessions", "odd")) != "theirs" {
		t.Error("the shared entry was changed")
	}
}

func TestSyncKeepsTheSessionsFolderWhenAMoveFails(t *testing.T) {
	_, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")
	old := rename
	t.Cleanup(func() { rename = old })
	rename = func(from, to string) error {
		if strings.HasPrefix(from, filepath.Join(acct, "sessions")+string(filepath.Separator)) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
		}
		return old(from, to)
	}

	rep, err := Sync(acct, shared)

	if err != nil || len(rep.Errors) != 1 || !errors.Is(rep.Errors[0].Err, syscall.EXDEV) {
		t.Fatalf("Sync = %+v, %v; want the move error", rep, err)
	}
	if readT(t, filepath.Join(acct, "sessions", "100.json")) != "mine" || present(filepath.Join(shared, "sessions", "100.json")) {
		t.Error("the record was not left where it was")
	}
}

func TestSyncDoesNotMergeSessionsOutsideAnAccountsFolder(t *testing.T) {
	root, shared := sharedFixture(t)
	mkdirT(t, filepath.Join(shared, "sessions"))
	acct := filepath.Join(root, "elsewhere", "work")
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")

	rep, err := Sync(acct, shared)

	if err != nil || len(rep.Errors) != 1 || readT(t, filepath.Join(acct, "sessions", "100.json")) != "mine" {
		t.Errorf("Sync = %+v, %v; want an error and the folder left alone", rep, err)
	}
}

func TestPlanLeavesARealSessionsFolderAloneWhenTheSharedHomeHasNone(t *testing.T) {
	_, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")
	if err := os.Remove(filepath.Join(shared, "sessions")); err != nil {
		t.Fatal(err)
	}

	if steps := mustPlan(t, acct, shared); len(steps) != 0 {
		t.Errorf("planned %v, want nothing", steps)
	}
}

func TestSyncAfterAMergeChangesNothing(t *testing.T) {
	_, shared, acct := mergeFixture(t)
	writeT(t, filepath.Join(acct, "sessions", "100.json"), "mine")
	mustSync(t, acct, shared)

	if steps := mustPlan(t, acct, shared); len(steps) != 0 {
		t.Errorf("planned %v after the merge", steps)
	}
}
