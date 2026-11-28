package selfhost

import (
	"nvs-server/models"
)

func ConfigSummary() map[string]interface{} {
	return map[string]interface{}{
		"source_required": SourceRequiredByConfig(),
		"local_exec":      false,
		"note":            "本机执行为预留能力，当前不接受启用",
	}
}

func SaveSourceRequiredConfig(v bool) error {
	if v {
		return models.SetPlatformConfig(SourceRequiredConfigKey, "1")
	}
	return models.SetPlatformConfig(SourceRequiredConfigKey, "0")
}
