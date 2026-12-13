package cli

import (
	"path/filepath"
)

// officeJobLabel is the launchd label `clalt office autostart on` installed the
// office under, before the office moved to deskside.
const officeJobLabel = "com.dhitalkamal.clalt.office"

// oldOfficeJob is the file of the old office autostart job, empty when there is
// none. only macOS ever had one.
func oldOfficeJob(goos string) string {
	if goos != "darwin" {
		return ""
	}
	p := filepath.Join(homeDir(), "Library", "LaunchAgents", officeJobLabel+".plist")
	if !exists(p) {
		return ""
	}
	return p
}

// officeJobCheck reports the old office job: it starts `clalt office` at every
// login, which is gone now, so it only fails.
func officeJobCheck(goos string) checkResult {
	p := oldOfficeJob(goos)
	if p == "" {
		return result("leftover", "oldOfficeJob", statusOK, "no old office job")
	}
	return result("leftover", "oldOfficeJob", statusWarn,
		"the old office job is still installed: %s. the office moved to its own tool, deskside, so it fails at every login. run 'launchctl bootout gui/$(id -u)/%s', then delete the file",
		p, officeJobLabel)
}
