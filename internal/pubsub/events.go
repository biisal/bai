package broker

type EventType int

const (
	EventUserMessage EventType = iota
	EventCustomTool
	EventAgentThinking
	EventAgentResponse
	EventAgentAsk
	EventAgentError
	EventSystemNotice
	EventSystemNoticeError
	EventStreamStarted
	EventToolFileReading
	EventToolFileWriting
	EventToolBash
	EventStreamDone
)
