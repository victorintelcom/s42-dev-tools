package publish

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	plog "github.com/apache/pulsar-client-go/pulsar/log"
)

// Publisher sends a payload, encoded with the given Avro schema, to a topic.
type Publisher interface {
	Publish(ctx context.Context, topic, avroSchema string, payload map[string]any) (messageID string, err error)
	Close()
}

// Pulsar publishes through a client that is created on first use and reused afterwards.
type Pulsar struct {
	URL string

	mu     sync.Mutex
	client pulsar.Client
}

func (p *Pulsar) getClient() (pulsar.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, nil
	}
	c, err := pulsar.NewClient(pulsar.ClientOptions{
		URL:               p.URL,
		ConnectionTimeout: 10 * time.Second,
		OperationTimeout:  10 * time.Second,
		// the client's log output would otherwise corrupt the terminal UI
		Logger: plog.DefaultNopLogger(),
	})
	if err != nil {
		return nil, err
	}
	p.client = c
	return c, nil
}

func (p *Pulsar) Publish(ctx context.Context, topic, avroSchema string, payload map[string]any) (string, error) {
	client, err := p.getClient()
	if err != nil {
		return "", err
	}
	producer, err := client.CreateProducer(pulsar.ProducerOptions{
		Topic:  topic,
		Schema: pulsar.NewAvroSchema(avroSchema, nil),
	})
	if err != nil {
		return "", fmt.Errorf("create producer: %w", err)
	}
	defer producer.Close()

	id, err := producer.Send(ctx, &pulsar.ProducerMessage{Value: payload})
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	return fmt.Sprint(id), nil
}

func (p *Pulsar) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		p.client.Close()
		p.client = nil
	}
}
