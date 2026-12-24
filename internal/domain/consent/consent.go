package consent

type Consent struct {
	Required    bool
	Permissions []Permission
}

func For(
	permissions []Permission,
) Consent {
	return Consent{Required: len(permissions) > 0, Permissions: permissions}
}
