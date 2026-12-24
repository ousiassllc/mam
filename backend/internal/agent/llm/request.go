package llm

// Request is one model call. The prompt is text; Agents that judge pictures (AI Video Judge)
// attach them as Images.
type Request struct {
	System string
	User   string
	// Images are shown to the model after User, in order (multimodal Agents only).
	Images []Image
	// Audio are sound clips the model listens to; only Gemini takes them (forProvider).
	Audio []Audio
	// MaxTokens bounds the answer. Zero selects DefaultMaxTokens.
	MaxTokens int
	// JSON asks the provider for a JSON object answer where it has such a mode.
	JSON bool
}

// Image is a picture attached to a Request. Caption, when set, is given to the model as text
// just before the picture (e.g. "frame 3, t=1.5s").
type Image struct {
	MimeType string
	Data     []byte
	Caption  string
}

// Audio is a sound clip a model listens to.
type Audio struct {
	MimeType string
	Data     []byte
	Caption  string
}

// audioUnheardNote replaces the sound of a request on a provider that does not take sound, so that the
// model says it heard nothing instead of judging what it cannot hear.
const audioUnheardNote = "\n\nNOTE: the audio clip could not be attached to this model. You have NOT heard any sound: say so and do not judge the sound."

// forProvider is req as provider p can take it.
func forProvider(req Request, p Provider) Request {
	if len(req.Audio) > 0 && p != ProviderGoogle {
		req.Audio, req.User = nil, req.User+audioUnheardNote
	}
	return req
}
