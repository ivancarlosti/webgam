package services

import "time"

// nowUTC is the single clock of the service layer; every persisted timestamp is
// UTC so the audit trail sorts correctly across hosts.
func nowUTC() time.Time { return time.Now().UTC() }
