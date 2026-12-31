package kit

import "testing"

func TestFlowShaderCompiles(t *testing.T) {
	if flowing().Shader == nil || flowingInk().Shader == nil || flowingGauge().Shader == nil {
		t.Fatal("no shader")
	}
}
