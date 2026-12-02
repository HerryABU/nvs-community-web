package selfhost

import (
	"nvs-server/models"
)

func ConfigSummary() map[string]interface{} {
	p := GetExecPolicy()
	return map[string]interface{}{
		"source_required": SourceRequiredByConfig(),
		"local_exec":      p.Enabled,
		"exec_policy":     p,
		"exec_note":       p.Reason,
	}
}

func SaveSourceRequiredConfig(v bool) error {
	if v {
		return models.SetPlatformConfig(SourceRequiredConfigKey, "1")
	}
	return models.SetPlatformConfig(SourceRequiredConfigKey, "0")
}
