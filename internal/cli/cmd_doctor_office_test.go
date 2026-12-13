package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// plantOfficeJob writes the launchd file the old `clalt office autostart on`
// left in home.
func plantOfficeJob(t *testing.T, home string) string {
	t.Helper()
	p := filepath.Join(home, "Library", "LaunchAgents", "com.dhitalkamal.clalt.office.plist")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTheOldOfficeJobIsOnlyLookedForOnMacOS(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := oldOfficeJob("darwin"); got != "" {
		t.Errorf("found %q in an empty home", got)
	}
	plist := plantOfficeJob(t, home)
	if got := oldOfficeJob("darwin"); got != plist {
		t.Errorf("darwin: oldOfficeJob = %q, want %q", got, plist)
	}
	for _, goos := range []string{"linux", "windows"} {
		if got := oldOfficeJob(goos); got != "" {
			t.Errorf("%s: oldOfficeJob = %q, the office only ever started at login on macOS", goos, got)
		}
	}
}

func TestDoctorReportsTheOldOfficeJobWithHowToRemoveItAndLeavesItAlone(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the office autostart job only ever existed on macOS")
	}
	e := newEnv(t)
	_, rep := doctor(t, e)
	rep.want(t, "leftover", "oldOfficeJob", "ok", "")

	plist := plantOfficeJob(t, e.home)
	code, rep := doctor(t, e)

	rep.want(t, "leftover", "oldOfficeJob", "warn", plist)
	rep.want(t, "leftover", "oldOfficeJob", "warn", "launchctl bootout gui/$(id -u)/com.dhitalkamal.clalt.office")
	rep.want(t, "leftover", "oldOfficeJob", "warn", "deskside")
	if code != 0 {
		t.Errorf("a leftover is a warning, exit %d", code)
	}
	if !exists(plist) {
		t.Error("doctor deleted the job file")
	}
}
