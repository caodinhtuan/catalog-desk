package shared

func identityFields(p Page) []FormField {
	var fields []Field
	switch p.Kind {
	case "login":
		fields = []Field{
			{Name: "email", Label: emailAddressLabel, Kind: "email", Required: true, Max: 254},
			{Name: "password", Label: "Password", Kind: "password", Ref: "login", Required: true, Max: 1024},
		}
	case "register":
		fields = []Field{
			TextField("full_name", fullNameLabel, 120, true),
			{Name: "email", Label: emailAddressLabel, Kind: "email", Ref: "register", Required: true, Max: 254},
			{
				Name:     "new_password",
				Label:    "Password",
				Kind:     "password",
				Required: true,
				Max:      1024,
				Help:     "Use at least 12 characters.",
			},
			{Name: "confirm_password", Label: "Confirm password", Kind: "password", Required: true, Max: 1024},
		}
	case "profile":
		fields = []Field{
			TextField("full_name", fullNameLabel, 120, true),
			{Name: "email", Label: emailAddressLabel, Kind: "email", Required: true, Max: 254},
			TextField("job_title", "Job title", 120, false),
			{Name: "current_password", Label: "Current password", Kind: "password", Max: 1024},
			{
				Name:  "new_password",
				Label: "New password",
				Kind:  "password",
				Max:   1024,
				Help:  "Use at least 12 characters. Leave blank to keep your current password.",
			},
			{Name: "confirm_password", Label: "Confirm new password", Kind: "password", Max: 1024},
		}
	case "settings":
		fields = []Field{
			TextField("name", "Workspace name", 80, true),
			{
				Name:  "contact_email",
				Label: "Support email",
				Kind:  "email",
				Max:   254,
				Help:  "Displayed in the workspace header for your team.",
			},
			{
				Name:     "low_stock_threshold",
				Label:    "Low stock threshold",
				Kind:     "number",
				Required: true,
				Max:      1000000,
				Help:     "Balances at or below this quantity are counted on the overview.",
			},
		}
	case "permission-form":
		fields = []Field{
			TextField("name", "Permission name", 120, true),
			TextField("group_name", "Group", 80, true),
			TextField("description", "Description", 300, false),
		}
		if p.ID == "" {
			fields = append(
				[]Field{
					{
						Name:     "slug",
						Label:    "Permission code",
						Kind:     "text",
						Max:      64,
						Required: true,
						Help:     "Example: catalog.products:update. Display names can change; permission codes stay stable.",
					},
				}, fields...,
			)
		}
	case "role-form":
		fields = []Field{TextField("name", "Role name", 80, true), TextField("description", "Description", 300, false)}
		if p.ID == "" {
			fields = append([]Field{TextField("slug", "Role code", 32, true)}, fields...)
		}
	case "user-form":
		fields = []Field{
			TextField("full_name", fullNameLabel, 120, true),
			{Name: "email", Label: emailAddressLabel, Kind: "email", Required: true, Max: 254},
			StatusField(),
			{
				Name:     "password",
				Label:    "Password",
				Kind:     "password",
				Required: p.ID == "",
				Max:      1024,
				Help:     "Use at least 12 characters. Leave blank when editing to keep the current password.",
			},
		}
	default:
		return p.Fields
	}
	var out []FormField
	for _, f := range fields {
		ff := FormField{Field: f, Value: p.Values[f.Name], Error: p.Errors[f.Name]}
		if f.Name == "status" {
			ff.Options = []Option{{Value: "active", Label: "Active"}, {Value: "inactive", Label: "Inactive"}}
		}
		out = append(out, ff)
	}
	return out
}

const emailAddressLabel = "Email address"

const fullNameLabel = "Full name"
