package kafkautil

import (
	"context"

	"github.com/segmentio/kafka-go"
)

// NewWriter creates a producer writer: key-hash balancing (events with the
// same key stay ordered) and topic auto-creation for the learning setup.
func NewWriter(brokers []string, topic string) *kafka.Writer {
	return &kafka.Writer{
		Addr:                   kafka.TCP(brokers...),
		Topic:                  topic,
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireOne,
		AllowAutoTopicCreation: true, // fine for a learning project, in prod topics are provisioned
	}
}

// NewReader creates a consumer-group reader; a new group starts from the
// earliest offset so it must not skip events published before the first run.
func NewReader(brokers []string, topic, groupID string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:     brokers,
		Topic:       topic,
		GroupID:     groupID,
		StartOffset: kafka.FirstOffset,
	})
}

// Ping checks that at least one broker is reachable and responds to a
// metadata request. Writers and readers connect lazily, so without a ping
// a missing broker would only surface on the first message.
func Ping(ctx context.Context, brokers []string) error {
	var lastErr error
	for _, broker := range brokers {
		conn, err := kafka.DialContext(ctx, "tcp", broker)
		if err != nil {
			lastErr = err
			continue
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		_, err = conn.Brokers()
		_ = conn.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return nil
	}
	return lastErr
}
