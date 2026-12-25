package configtest

func init() {
	// The core nodes of ComfyUI v0.42.1 that the MiniMax H3 templates of Issue #1307 add (comfy_extras/nodes_minimax_h3.py MiniMaxH3ImageToVideo /
	// MiniMaxH3ReferenceToVideo and nodes_audio.py VAEDecodeAudio).
	coreNodes = append(coreNodes, "MiniMaxH3ImageToVideo", "MiniMaxH3ReferenceToVideo", "VAEDecodeAudio")
}
