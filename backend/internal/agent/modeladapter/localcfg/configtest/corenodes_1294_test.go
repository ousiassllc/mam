package configtest

func init() {
	// The core node of ComfyUI v0.42.1 that the Ming-Image template of Issue #1294 adds (comfy_extras/nodes_model_advanced.py ModelSamplingFlux).
	coreNodes = append(coreNodes, "ModelSamplingFlux")
}
