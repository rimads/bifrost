package openai

import "fmt"

// streamParseFailure describes a stream event that did not parse, without its text: the
// parser's error quotes the event, which holds model output. The usual cause is a stream
// that stopped inside an event.
func streamParseFailure(err error, event string) string {
	return fmt.Sprintf("Failed to parse stream response (%T, event of %d bytes)", err, len(event))
}
