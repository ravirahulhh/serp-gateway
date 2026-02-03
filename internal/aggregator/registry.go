package aggregator

import (
	"serp-proxy/pkg/engine"
)

// MapRegistry is a simple engine registry backed by a map.
type MapRegistry struct {
	engines map[string]engine.Engine
}

// NewMapRegistry creates a registry with the given engines (e.g. "google" -> Serper, "baidu" -> Qianfan).
func NewMapRegistry(engines map[string]engine.Engine) *MapRegistry {
	if engines == nil {
		engines = make(map[string]engine.Engine)
	}
	return &MapRegistry{engines: engines}
}

// GetEngine returns the engine by name, or nil if not found.
func (r *MapRegistry) GetEngine(name string) engine.Engine {
	return r.engines[name]
}

// Ensure MapRegistry implements EngineRegistry.
var _ EngineRegistry = (*MapRegistry)(nil)
