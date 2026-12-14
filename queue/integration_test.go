package queue

// Integration tests of publish, consume, retry and DLQ against one shared LocalStack container.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/GunarsK-portfolio/portfolio-common/config"
	"github.com/GunarsK-portfolio/portfolio-common/logger"
)

var (
	localstackOnce      sync.Once
	localstackContainer testcontainers.Container
	localstackEndpoint  string
	localstackErr       error
)

const testRegion = "eu-west-1"

// callTimeout bounds each SDK call a helper makes, on top of any long-poll wait, so a hung LocalStack fails the test instead of stalling it.
const callTimeout = 10 * time.Second

func TestMain(m *testing.M) {
	// LocalStack accepts any credentials, but the signer needs some.
	_ = os.Setenv("AWS_ACCESS_KEY_ID", "test")
	_ = os.Setenv("AWS_SECRET_ACCESS_KEY", "test")

	code := m.Run()
	if localstackContainer != nil {
		_ = testcontainers.TerminateContainer(localstackContainer)
	}
	os.Exit(code)
}

func startLocalStack() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "localstack/localstack:4.14@sha256:3ebc37595918b8accb852f8048fef2aff047d465167edd655528065b07bc364a",
			ExposedPorts: []string{"4566/tcp"},
			Env:          map[string]string{"SERVICES": "sqs", "DEBUG": "0"},
			WaitingFor:   wait.ForHTTP("/_localstack/health").WithPort("4566/tcp").WithStartupTimeout(4 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		localstackErr = err
		return
	}
	localstackContainer = container

	endpoint, err := container.PortEndpoint(ctx, "4566/tcp", "http")
	if err != nil {
		localstackErr = err
		return
	}
	localstackEndpoint = endpoint
}

// integrationConfig creates this test's queue pair; a missing Docker skips locally but fails in CI.
func integrationConfig(t *testing.T, name string, retryDelays []time.Duration) config.SQSConfig {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in -short mode")
	}
	localstackOnce.Do(startLocalStack)
	if localstackErr != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("LocalStack container unavailable in CI: %v", localstackErr)
		}
		t.Skipf("LocalStack container unavailable (is Docker running?): %v", localstackErr)
	}

	client := rawClient(t)
	return config.SQSConfig{
		QueueURL:          createQueue(t, client, name),
		DLQURL:            createQueue(t, client, name+"_dlq"),
		Region:            testRegion,
		Endpoint:          localstackEndpoint,
		RetryDelays:       retryDelays,
		VisibilityTimeout: time.Minute,
	}
}

// rawClient talks to LocalStack directly for setup and assertions.
func rawClient(t *testing.T) *sqs.Client {
	t.Helper()
	client, err := newSQSClient(t.Context(), config.SQSConfig{Region: testRegion, Endpoint: localstackEndpoint})
	if err != nil {
		t.Fatalf("build SQS client: %v", err)
	}
	return client
}

func createQueue(t *testing.T, client *sqs.Client, name string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), callTimeout)
	defer cancel()
	out, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{
		QueueName:  aws.String(name),
		Attributes: map[string]string{"VisibilityTimeout": "60"},
	})
	if err != nil {
		t.Fatalf("create queue %s: %v", name, err)
	}
	return aws.ToString(out.QueueUrl)
}

func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func newTestPublisher(t *testing.T, cfg config.SQSConfig, opts ...PublisherOption) *SQSPublisher {
	t.Helper()
	pub, err := NewSQSPublisher(t.Context(), cfg, opts...)
	if err != nil {
		t.Fatalf("NewSQSPublisher: %v", err)
	}
	t.Cleanup(func() { _ = pub.Close() })
	return pub
}

func newTestConsumer(t *testing.T, cfg config.SQSConfig) *SQSConsumer {
	t.Helper()
	consumer, err := NewSQSConsumer(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("NewSQSConsumer: %v", err)
	}
	t.Cleanup(func() { _ = consumer.Close() })
	return consumer
}

// receiveOne peeks one message with a 1s visibility, false when the queue stays empty.
func receiveOne(t *testing.T, client *sqs.Client, queueURL string, wait int32) (types.Message, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Duration(wait)*time.Second+callTimeout)
	defer cancel()
	out, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:                    aws.String(queueURL),
		MaxNumberOfMessages:         1,
		WaitTimeSeconds:             wait,
		VisibilityTimeout:           1,
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameApproximateReceiveCount},
		MessageAttributeNames:       []string{"All"},
	})
	if err != nil {
		t.Fatalf("receive from %s: %v", queueURL, err)
	}
	if len(out.Messages) == 0 {
		return types.Message{}, false
	}
	return out.Messages[0], true
}

// queueDepth counts visible plus in-flight messages, so a hidden undeleted message still shows.
func queueDepth(t *testing.T, client *sqs.Client, queueURL string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), callTimeout)
	defer cancel()
	out, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(queueURL),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameApproximateNumberOfMessages,
			types.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
		},
	})
	if err != nil {
		t.Fatalf("queue attributes of %s: %v", queueURL, err)
	}
	depth := 0
	for name, raw := range out.Attributes {
		n, err := strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("%s = %q is not numeric: %v", name, raw, err)
		}
		depth += n
	}
	return depth
}

// waitFor polls cond until it returns true or the timeout expires.
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out after %v waiting for %s", timeout, what)
}

func TestIntegration_PublishConsume(t *testing.T) {
	t.Parallel()
	cfg := integrationConfig(t, "it_happy", nil)
	pub := newTestPublisher(t, cfg)
	consumer := newTestConsumer(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	type seen struct {
		delivery  Delivery
		contextID string
	}
	received := make(chan seen, 1)
	consumeDone := make(chan struct{})
	go func() {
		defer close(consumeDone)
		_ = consumer.Consume(ctx, func(handlerCtx context.Context, d Delivery) error {
			received <- seen{delivery: d, contextID: logger.GetCorrelationID(handlerCtx)}
			return nil
		})
	}()

	pubCtx := logger.AddCorrelationID(ctx, "corr-12345")
	if err := pub.Publish(pubCtx, map[string]string{"hello": "world"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case s := <-received:
		var payload map[string]string
		if err := json.Unmarshal(s.delivery.Body, &payload); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		if payload["hello"] != "world" {
			t.Errorf("payload = %v, want hello=world", payload)
		}
		if s.delivery.MessageID == "" {
			t.Error("expected a message id on the delivery")
		}
		if s.delivery.CorrelationID != "corr-12345" {
			t.Errorf("delivery correlation ID = %q, want corr-12345", s.delivery.CorrelationID)
		}
		if s.contextID != "corr-12345" {
			t.Errorf("handler context correlation ID = %q, want corr-12345", s.contextID)
		}
	case <-ctx.Done():
		t.Fatal("message was not consumed before timeout")
	}

	// Consume drains in-flight handlers, so the message is settled once it returns.
	cancel()
	<-consumeDone
	if depth := queueDepth(t, rawClient(t), cfg.QueueURL); depth != 0 {
		t.Errorf("queue holds %d messages, want 0 after the handler succeeded", depth)
	}
}

func TestIntegration_ConstructorRejectsBadQueues(t *testing.T) {
	t.Parallel()
	cfg := integrationConfig(t, "it_missing", nil)
	missing := localstackEndpoint + "/000000000000/it_missing_typo"

	t.Run("publisher main queue", func(t *testing.T) {
		broken := cfg
		broken.QueueURL = missing
		if _, err := NewSQSPublisher(t.Context(), broken); !errors.Is(err, ErrQueueUnavailable) {
			t.Errorf("NewSQSPublisher() = %v, want ErrQueueUnavailable", err)
		}
	})

	t.Run("consumer main queue", func(t *testing.T) {
		broken := cfg
		broken.QueueURL = missing
		if _, err := NewSQSConsumer(t.Context(), broken, testLogger()); !errors.Is(err, ErrQueueUnavailable) {
			t.Errorf("NewSQSConsumer() = %v, want ErrQueueUnavailable", err)
		}
	})

	t.Run("consumer DLQ", func(t *testing.T) {
		broken := cfg
		broken.DLQURL = missing
		if _, err := NewSQSConsumer(t.Context(), broken, testLogger()); !errors.Is(err, ErrQueueUnavailable) {
			t.Errorf("NewSQSConsumer() = %v, want ErrQueueUnavailable for an unreachable DLQ", err)
		}
	})

	t.Run("consumer DLQ is the source queue", func(t *testing.T) {
		broken := cfg
		broken.DLQURL = cfg.QueueURL
		if _, err := NewSQSConsumer(t.Context(), broken, testLogger()); !errors.Is(err, ErrDLQIsSourceQueue) {
			t.Errorf("NewSQSConsumer() = %v, want ErrDLQIsSourceQueue", err)
		}
	})
}

func TestIntegration_PermanentErrorToDLQ(t *testing.T) {
	t.Parallel()
	// A long ladder proves the message did NOT take the retry path.
	cfg := integrationConfig(t, "it_perm", []time.Duration{30 * time.Second})
	pub := newTestPublisher(t, cfg)
	consumer := newTestConsumer(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var attempts atomic.Int32
	consumeDone := make(chan struct{})
	go func() {
		defer close(consumeDone)
		_ = consumer.Consume(ctx, func(context.Context, Delivery) error {
			attempts.Add(1)
			return Permanent(errors.New("malformed payload"))
		})
	}()

	if err := pub.Publish(ctx, map[string]string{"job": "broken"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	client := rawClient(t)
	var quarantined types.Message
	waitFor(t, 30*time.Second, "permanent failure to reach the DLQ", func() bool {
		m, ok := receiveOne(t, client, cfg.DLQURL, 1)
		if ok {
			quarantined = m
		}
		return ok
	})

	if got := aws.ToString(quarantined.MessageAttributes[sourceIDAttribute].StringValue); got == "" {
		t.Error("DLQ copy should carry the source message id for deduping")
	}

	// The DLQ copy lands before the source delete, so stop the consumer before checking.
	cancel()
	<-consumeDone

	if got := attempts.Load(); got != 1 {
		t.Errorf("handler attempts = %d, want 1 (no retries for permanent errors)", got)
	}
	if depth := queueDepth(t, client, cfg.QueueURL); depth != 0 {
		t.Errorf("source queue holds %d messages, want 0 after quarantine", depth)
	}
}

func TestIntegration_LadderIndexedByAttemptNotReceiveCount(t *testing.T) {
	t.Parallel()
	// A quick redelivery proves the short first step was used although the receive count points at the 60s step.
	cfg := integrationConfig(t, "it_ladder", []time.Duration{2 * time.Second, 60 * time.Second})
	pub := newTestPublisher(t, cfg)
	consumer := newTestConsumer(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := pub.Publish(ctx, map[string]string{"job": "operational-receives"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	// Burn a receive the way a rolling deploy would, without ever handling it.
	client := rawClient(t)
	waitFor(t, 20*time.Second, "the message to be received", func() bool {
		_, ok := receiveOne(t, client, cfg.QueueURL, 1)
		return ok
	})

	var calls atomic.Int32
	handled := make(chan Delivery, 4)
	go func() {
		_ = consumer.Consume(ctx, func(_ context.Context, d Delivery) error {
			handled <- d
			if calls.Add(1) == 1 {
				return WithAttempt(1, errors.New("provider timeout"))
			}
			return nil
		})
	}()

	var first Delivery
	select {
	case first = <-handled:
	case <-ctx.Done():
		t.Fatal("message was not handled before timeout")
	}
	if first.ReceiveCount < 2 {
		t.Fatalf("first handled delivery ReceiveCount = %d, want at least 2", first.ReceiveCount)
	}

	var second Delivery
	select {
	case second = <-handled:
	case <-time.After(45 * time.Second):
		t.Fatal("redelivery did not arrive on the first ladder step; the receive count indexed it")
	}
	if gap := second.ReceivedAt.Sub(first.ReceivedAt); gap < time.Second {
		t.Errorf("redelivery arrived %v after the first receive, want at least the 2s first step", gap)
	}
}

func TestIntegration_ShutdownReturnsMessageImmediately(t *testing.T) {
	t.Parallel()
	cfg := integrationConfig(t, "it_shutdown", []time.Duration{60 * time.Second})
	pub := newTestPublisher(t, cfg)
	consumer := newTestConsumer(t, cfg)

	rootCtx, rootCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer rootCancel()

	consumeCtx, consumeCancel := context.WithCancel(rootCtx)
	defer consumeCancel()

	started := make(chan struct{})
	consumeDone := make(chan error, 1)
	go func() {
		consumeDone <- consumer.Consume(consumeCtx, func(handlerCtx context.Context, _ Delivery) error {
			close(started)
			<-handlerCtx.Done()
			return handlerCtx.Err()
		})
	}()

	if err := pub.Publish(rootCtx, map[string]string{"job": "long"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case <-started:
	case <-rootCtx.Done():
		t.Fatal("handler did not start before timeout")
	}

	consumeCancel()
	select {
	case err := <-consumeDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Consume returned %v, want context.Canceled", err)
		}
	case <-rootCtx.Done():
		t.Fatal("Consume did not return after cancellation")
	}

	// The 60s visibility is still running, so a quick redelivery proves the shutdown handed it back.
	client := rawClient(t)
	var redelivered types.Message
	waitFor(t, 20*time.Second, "the message to be immediately visible again", func() bool {
		m, ok := receiveOne(t, client, cfg.QueueURL, 1)
		if ok {
			redelivered = m
		}
		return ok
	})

	raw := redelivered.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)]
	count, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("receive count %q is not numeric: %v", raw, err)
	}
	if count < 2 {
		t.Errorf("receive count = %d, want at least 2 (the shutdown costs a receive)", count)
	}
}

func TestIntegration_ConcurrentConsumption(t *testing.T) {
	t.Parallel()
	cfg := integrationConfig(t, "it_conc", nil)
	cfg.MaxNumberOfMessages = 3
	cfg.ConsumerConcurrency = 3
	pub := newTestPublisher(t, cfg)
	consumer := newTestConsumer(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	for i := range 3 {
		if err := pub.Publish(ctx, map[string]int{"n": i}); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	// Each handler holds until a second one has started, so serial dispatch never gets past the first.
	var started atomic.Int32
	overlapped := make(chan struct{})
	done := make(chan struct{}, 3)
	go func() {
		_ = consumer.Consume(ctx, func(handlerCtx context.Context, _ Delivery) error {
			if started.Add(1) == 2 {
				close(overlapped)
			}
			select {
			case <-overlapped:
			case <-handlerCtx.Done():
				return handlerCtx.Err()
			}
			done <- struct{}{}
			return nil
		})
	}()

	for range 3 {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatalf("%d handler(s) started before timeout, want 3 with at least 2 overlapping", started.Load())
		}
	}
}
