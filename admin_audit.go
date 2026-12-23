package custd

import "regexp"

var auditEventUUIDPattern = regexp.MustCompile(
	`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func checkAuditEvents(list *AuditListResponse) error {
	for _, event := range list.Events {
		if err := checkAuditEvent(&event); err != nil {
			return err
		}
	}
	return nil
}

func checkAuditEvent(event *AuditEvent) error {
	if !auditEventUUIDPattern.MatchString(event.EventID) {
		return validationErrorf("custd: audit event eventId must be a UUID")
	}
	return nil
}
