package defender

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"timeline-downloader/internal/access"
	"timeline-downloader/internal/timeline"
)

// Use only the stable account identifier returned by the SDK. A display
// name or email can change. Browser cases are never eligible for Windows
// background collection, even when the same person uses both sign-in paths.
const browserBinding = "browser:"

func (c *Client) caseOwner() string {
	if who, ok := c.DailyIdentity(); ok {
		return who.Binding
	}
	if c == nil || c.native != nil || c.account == "" || c.app == "" || c.Tenant == "" {
		return ""
	}
	hash := sha256.Sum256([]byte(strings.ToLower(c.app+"|"+c.Tenant) + "|" + c.account))
	return browserBinding + hex.EncodeToString(hash[:])
}

// CaseMethod tells the UI which sign-in option to select without sharing
// the account fingerprint. An unbound legacy case has no known method.
func CaseMethod(db *timeline.Store) string {
	if db == nil || db.Work.OwnerBinding == "" {
		return ""
	}
	if strings.HasPrefix(db.Work.OwnerBinding, browserBinding) {
		return "browser"
	}
	return "windows"
}

// CheckCase runs before copying a case, requesting any workspace access,
// collecting records or comparing counts. An old case without an owner
// can use its original directory, but cannot acquire a new owner on retry.
func (c *Client) CheckCase(db *timeline.Store) error {
	sameDirectory := c != nil && db != nil && db.Info.Tenant != "" && strings.EqualFold(c.Tenant, db.Info.Tenant)
	if method := CaseMethod(db); method != "" && (!sameDirectory || db.Work.OwnerBinding != c.caseOwner()) {
		action := access.WindowsCase
		if method == "browser" {
			action = access.BrowserCase
		}
		return access.New(action, access.CaseMismatch, errAccess)
	}
	if !sameDirectory {
		return errors.New("reconnect to the original Microsoft directory for this investigation")
	}
	return nil
}
