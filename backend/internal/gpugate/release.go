package gpugate

// ReleaseError is a local LLM server of mam that could not be made to give the GPU back, so the generation must not start.
// Label names the server.
type ReleaseError struct {
	Label string
	Err   error
}

func (e *ReleaseError) Error() string {
	return "GPU を空けるために、この PC の " + e.Label + " を止められ（降ろせ）ませんでした。モデルマネージャーの「ローカル LLM」で停止してから、もう一度実行してください: " + e.Err.Error()
}

func (e *ReleaseError) Unwrap() error { return e.Err }
