package services

// Action categories, used to group the recipes in the UI.
const (
	CategoryInspect   = "inspect"
	CategoryGroups    = "groups"
	CategoryDrive     = "drive"
	CategoryCalendars = "calendars"
	CategoryGmail     = "gmail"
)

// actionsCatalog is the whole feature: declarative recipes translated from the
// offboarding scripts of `ivancarlosti/saasadmin` (lib/GoogleWorkspace.ps1) to
// GAM 7 verbs, verified against the GAM wiki for v7.11.1.
//
// Rules every recipe follows:
//
//   - one argv element per token, never a shell line, so nothing is expanded;
//   - placeholders are {{param}}, {{user.local}}, {{user.domain}}, {{stamp}} and
//     {{captured.<name>}} for a value scraped from an earlier step;
//   - GAM never prompts, so every step carries its own flags (`doit`-style);
//   - best-effort steps (reports, and removals that may legitimately fail) set
//     ContinueOnError so the rest of the recipe still runs; the run is still
//     reported as failed, so nobody misses the problem;
//   - MinTimeoutSeconds reflects the delays plus the slowest API call, because
//     the run holds one GAM_TIMEOUT_SECONDS budget from start to finish.
var actionsCatalog = []Action{
	{
		ID:                "inspect-user",
		Category:          CategoryInspect,
		Title:             "Inspect a user",
		Summary:           "Read-only sweep: account and licence, calendars and mail delegates.",
		MinTimeoutSeconds: 120,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Account, licence and groups", Argv: []string{"info", "user", "{{user}}"}},
			{Title: "Calendars", Argv: []string{"user", "{{user}}", "show", "calendars"}},
			{Title: "Mail delegates", Argv: []string{"user", "{{user}}", "show", "delegates"}},
		},
	},
	{
		ID:                "inspect-domain",
		Category:          CategoryInspect,
		Title:             "Inspect the domain",
		Summary:           "Read-only snapshot of the domain, its groups, organisational units and licences.",
		MinTimeoutSeconds: 120,
		Steps: []ActionStep{
			{Title: "Domain information", Argv: []string{"info", "domain"}},
			{Title: "Groups", Argv: []string{"print", "groups"}},
			{Title: "Organisational units", Argv: []string{"print", "ous"}},
			{Title: "Licences", Argv: []string{"print", "licenses"}},
		},
	},
	{
		ID:                "list-users-groups",
		Category:          CategoryInspect,
		Title:             "List users and groups",
		Summary:           "Read-only directory listing: every user and every group in the domain, as CSV.",
		MinTimeoutSeconds: 120,
		Steps: []ActionStep{
			{Title: "Users", Argv: []string{"print", "users", "fields", "primaryEmail,fullname"}},
			{Title: "Groups", Argv: []string{"print", "groups", "fields", "email,name"}},
		},
	},
	{
		ID:                "inspect-drive",
		Category:          CategoryInspect,
		Title:             "List a user's Drive files",
		Summary:           "Read-only listing of every file in My Drive. A large drive prints a lot of output and can take minutes.",
		MinTimeoutSeconds: 300,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Drive files", Argv: []string{"user", "{{user}}", "show", "filelist"}},
		},
	},
	{
		ID:                "add-user-to-group",
		Category:          CategoryGroups,
		Title:             "Add a user to a group",
		Summary:           "Adds the member and reads the group back, so the membership is proven, not assumed.",
		Destructive:       true,
		MinTimeoutSeconds: 120,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "group", Label: "Group", Kind: ParamGroup, Required: true, Placeholder: "team@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Add the member", Argv: []string{"update", "group", "{{group}}", "add", "member", "{{user}}"}},
			{Title: "Read the group back", Argv: []string{"info", "group", "{{group}}"}},
		},
	},
	{
		ID:                "offboard-user",
		Category:          CategoryGroups,
		Title:             "Offboard a user into a redirect group",
		Summary:           "Removes the user from every group, adds them to the redirect group and reads it back.",
		Destructive:       true,
		MinTimeoutSeconds: 180,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "group", Label: "Redirect group", Kind: ParamGroup, Required: true, Placeholder: "redirect@example.com",
				Help: "The group that keeps receiving the user's mail and files."},
		},
		Steps: []ActionStep{
			{Title: "Remove every group membership", Argv: []string{"user", "{{user}}", "delete", "groups"},
				ContinueOnError: true},
			{Title: "Add the redirect group", Argv: []string{"update", "group", "{{group}}", "add", "member", "{{user}}"}},
			{Title: "Read the group back", Argv: []string{"info", "group", "{{group}}"}},
		},
	},
	{
		ID:                "move-drive-shared",
		Category:          CategoryDrive,
		Title:             "Move a user's Drive into an existing Shared Drive",
		Summary:           "Moves everything in My Drive into the Shared Drive and shows the drive afterwards.",
		Destructive:       true,
		MinTimeoutSeconds: 300,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "shared_drive", Label: "Shared Drive ID", Kind: ParamDrive, Required: true, Placeholder: "0AJAbc123",
				Help: "The user must already be an organizer of the Shared Drive."},
		},
		Steps: []ActionStep{
			{Title: "Move My Drive into the Shared Drive",
				Argv: []string{"user", "{{user}}", "move", "drivefile", "root",
					"shareddriveparentid", "{{shared_drive}}", "mergewithparent"}},
			{Title: "Show the Shared Drive", Argv: []string{"print", "shareddrives"}, ContinueOnError: true},
		},
	},
	{
		ID:                "move-drive-new-shared",
		Category:          CategoryDrive,
		Title:             "Create a Shared Drive and move a user's Drive into it",
		Summary:           "Creates the Shared Drive, waits for it, moves My Drive into it and shows the ACLs.",
		Destructive:       true,
		MinTimeoutSeconds: 600,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "name", Label: "Shared Drive name", Kind: ParamText, Required: true,
				Placeholder: "Archive Jane Doe", Help: "The new drive is created by the console's admin account."},
		},
		Steps: []ActionStep{
			{Title: "Create the Shared Drive",
				Argv:           []string{"create", "shareddrive", "{{name}}", "returnidonly"},
				Capture:        "drive_id",
				CapturePattern: `(?m)^\s*(0A[0-9A-Za-z_-]{4,})\s*$`,
				CaptureHint: "the new Shared Drive ID could not be read from the output; create the drive by hand " +
					"and run \"Move a user's Drive into an existing Shared Drive\" with that ID"},
			{Title: "Wait for the new Shared Drive", Argv: []string{"print", "shareddrives"},
				DelaySeconds: 20, ContinueOnError: true},
			{Title: "Move My Drive into the new Shared Drive",
				Argv: []string{"user", "{{user}}", "move", "drivefile", "root",
					"shareddriveparentid", "{{captured.drive_id}}", "mergewithparent"}},
			{Title: "Show the Shared Drive ACLs", Argv: []string{"print", "shareddriveacls"}, ContinueOnError: true},
		},
	},
	{
		ID:                "transfer-drive",
		Category:          CategoryDrive,
		Title:             "Transfer a user's Drive to another user",
		Summary:           "Transfers ownership of every file, then lists what the source still owns.",
		Destructive:       true,
		MinTimeoutSeconds: 600,
		Params: []ActionParam{
			{Name: "user", Label: "From user", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "target", Label: "To user", Kind: ParamUser, Required: true, Placeholder: "manager@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Transfer ownership", Argv: []string{"user", "{{user}}", "transfer", "drive", "{{target}}"}},
			{Title: "What the source still owns", Argv: []string{"user", "{{user}}", "show", "filelist"},
				ContinueOnError: true},
		},
	},
	{
		ID:                "transfer-calendars",
		Category:          CategoryCalendars,
		Title:             "Transfer a calendar to another user",
		Summary:           "Lists the user's calendars, transfers the given one and shows its new owner.",
		Destructive:       true,
		MinTimeoutSeconds: 120,
		Params: []ActionParam{
			{Name: "user", Label: "User", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "calendar", Label: "Calendar ID", Kind: ParamCalendar, Required: true,
				Placeholder: "abc123@group.calendar.google.com",
				Help:        "Copy the ID from the calendar list the first step prints."},
			{Name: "target", Label: "New owner", Kind: ParamUser, Required: true, Placeholder: "manager@example.com"},
		},
		Steps: []ActionStep{
			{Title: "List the user's calendars", Argv: []string{"user", "{{user}}", "show", "calendars"}},
			{Title: "Transfer ownership", Argv: []string{"calendars", "{{calendar}}", "transfer", "ownership", "{{target}}"}},
			{Title: "Show the new owner", Argv: []string{"calendar", "{{calendar}}", "show", "settings",
				"fields", "id,summary,dataowner"}, ContinueOnError: true},
		},
	},
	{
		ID:                "add-delegate",
		Category:          CategoryGmail,
		Title:             "Grant mailbox delegation",
		Summary:           "Lets another account read and send mail for the user, then shows the delegate list.",
		Destructive:       true,
		MinTimeoutSeconds: 120,
		Params: []ActionParam{
			{Name: "user", Label: "Mailbox owner", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "delegate", Label: "Delegate", Kind: ParamUser, Required: true, Placeholder: "assistant@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Add the delegate", Argv: []string{"user", "{{user}}", "delegate", "to", "{{delegate}}"}},
			{Title: "Show the delegates", Argv: []string{"user", "{{user}}", "show", "delegates", "shownames"},
				ContinueOnError: true},
		},
	},
	{
		ID:                "remove-delegate",
		Category:          CategoryGmail,
		Title:             "Revoke mailbox delegation",
		Summary:           "Removes one delegate from the mailbox and shows what is left.",
		Destructive:       true,
		MinTimeoutSeconds: 120,
		Params: []ActionParam{
			{Name: "user", Label: "Mailbox owner", Kind: ParamUser, Required: true, Placeholder: "jane@example.com"},
			{Name: "delegate", Label: "Delegate", Kind: ParamUser, Required: true, Placeholder: "assistant@example.com"},
		},
		Steps: []ActionStep{
			{Title: "Remove the delegate", Argv: []string{"user", "{{user}}", "delete", "delegate", "{{delegate}}"}},
			{Title: "Show the delegates", Argv: []string{"user", "{{user}}", "show", "delegates", "shownames"},
				ContinueOnError: true},
		},
	},
}
