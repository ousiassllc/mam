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

// StuckError is a job of an ended call that the ComfyUI of Endpoint was not seen to stop: it may still use the GPU, so no
// generation starts until it is gone.
type StuckError struct{ Endpoint string }

func (e *StuckError) Error() string {
	return "この PC の ComfyUI（" + e.Endpoint + "）に送ったジョブが止まったことを確認できないため、GPU を使う生成を始められません。ComfyUI を再起動してから、もう一度実行してください"
}
