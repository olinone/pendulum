package plugins

// HelperSpec describes a runtime helper exposed by a plugin.
type HelperSpec struct {
	Name         string `json:"name"`
	ArgsHint     string `json:"argsHint,omitempty"`
	RequiresArgs bool   `json:"requiresArgs,omitempty"`
	Description  string `json:"description"`
	External     bool   `json:"external,omitempty"`
	Secret       bool   `json:"secret,omitempty"`
}

// SettingOption describes one choice for a "select" setting field.
type SettingOption struct {
	Label string `json:"label"`
	Value any    `json:"value"`
}

// SettingField declares a single configurable setting rendered in Settings -> Plugins.
type SettingField struct {
	Key         string          `json:"key"`
	Label       string          `json:"label"`
	Type        string          `json:"type"` // "string" | "number" | "boolean" | "select"
	Default     any             `json:"default,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	Description string          `json:"description,omitempty"`
	Options     []SettingOption `json:"options,omitempty"`
}

// Manifest describes a built-in or Git-installed Pendulum plugin.
type Manifest struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	Description    string         `json:"description"`
	Builtin        bool           `json:"builtin,omitempty"`
	SourceURL      string         `json:"sourceUrl,omitempty"`
	Entrypoint     string         `json:"entrypoint,omitempty"`
	Helpers        []HelperSpec   `json:"helpers,omitempty"`
	SettingsSchema []SettingField `json:"settingsSchema,omitempty"`
}

// Status reports live availability/health for a plugin.
type Status struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Message   string `json:"message,omitempty"`
}

// PluginInfo is the frontend-facing snapshot of a registered plugin.
type PluginInfo struct {
	Manifest   Manifest       `json:"manifest"`
	Enabled    bool           `json:"enabled"`
	Config     map[string]any `json:"config"`
	Status     Status         `json:"status"`
	CacheCount int            `json:"cacheCount"`
}
