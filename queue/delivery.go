package queue

import (
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// Delivery is the transport-neutral message a MessageHandler receives.
type Delivery struct {
	// Body is the raw message payload.
	Body []byte

	// MessageID is the queue's own id, carried into the DLQ copy on quarantine.
	MessageID string

	// CorrelationID links the message back to the originating request.
	CorrelationID string

	// ReceiveCount is the SQS ApproximateReceiveCount, used as ladder index only when no attempt was charged.
	ReceiveCount int

	// ReceivedAt is when this delivery was received, the start of the SQS visibility ceiling.
	ReceivedAt time.Time
}

// deliveryFrom builds the handler's view of an SQS message.
func deliveryFrom(m types.Message, receivedAt time.Time) Delivery {
	d := Delivery{
		MessageID:     aws.ToString(m.MessageId),
		CorrelationID: aws.ToString(m.MessageAttributes[correlationAttribute].StringValue),
		ReceiveCount:  1,
		ReceivedAt:    receivedAt,
	}
	if m.Body != nil {
		d.Body = []byte(*m.Body)
	}
	if n, err := strconv.Atoi(m.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)]); err == nil && n > 0 {
		d.ReceiveCount = n
	}
	return d
}
