package awx

// Common request payload field names.
//
// The create endpoints validate their input with ValidateParams and therefore
// need the field names as plain strings. The names are shared by many services,
// so they are defined once here instead of repeating the same literals in every
// service.
const (
	// fieldName is the mandatory field of nearly every create endpoint.
	fieldName = "name"
	// fieldID identifies the object referenced by an associate endpoint.
	fieldID = "id"
	// fieldInventory links hosts, groups and inventory sources to an inventory.
	fieldInventory = "inventory"
	// fieldOrganization links an object to an organization.
	fieldOrganization = "organization"
	// fieldAssociate asks AWX to associate the given object.
	fieldAssociate = "associate"
	// fieldDisassociate asks AWX to disassociate the given object.
	fieldDisassociate = "disassociate"
	// fieldUnifiedJobTemplate links a workflow node or schedule to a template.
	fieldUnifiedJobTemplate = "unified_job_template"
	// fieldRrule holds the recurrence rule of a schedule.
	fieldRrule = "rrule"
)
