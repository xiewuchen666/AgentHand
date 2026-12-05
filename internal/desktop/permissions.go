package desktop

// MacPermissionItem 描述 macOS 下的一项系统或文件夹访问权限。
type MacPermissionItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"` // granted | denied | manual | missing
	StatusLabel string `json:"status_label"`
	SettingsKey string `json:"settings_key"`
}

// PermissionSnapshot 封装当前平台的权限视图。
type PermissionSnapshot struct {
	Platform        string              `json:"platform"`
	IsElevated      bool                `json:"is_elevated"`
	AdminConfigured bool                `json:"admin_configured,omitempty"`
	AdminDisabled   bool                `json:"admin_disabled,omitempty"`
	AdminLegacy     bool                `json:"admin_legacy,omitempty"`
	AdminError      string              `json:"admin_error,omitempty"`
	MacItems        []MacPermissionItem `json:"mac_items,omitempty"`
}
