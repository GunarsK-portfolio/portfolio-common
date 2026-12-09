package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/GunarsK-portfolio/portfolio-common/config"
	"github.com/GunarsK-portfolio/portfolio-common/logger"
)

// Consumer errors
var (
	ErrConsumerClosed   = errors.New("consumer is closed")
	ErrAlreadyConsuming = errors.New("consumer is already consuming")
	ErrNotConsuming     = errors.New("consumer has not started")
	ErrReceiveFailed    = errors.New("failed to receive messages")
	ErrDLQIsSourceQueue = errors.New("DLQ is the source queue")
)

// Backoff between failed receives, so an outage does not spin the loop.
const (
	receiveInitialDelay = 1 * time.Second
	receiveMaxDelay     = 30 * time.Second
)

// settleTimeout bounds the detached call that settles a delivery.
const settleTimeout = 10 * time.Second

// receiveTimeoutMargin is how long a receive may run past its long-poll wait before it counts as stalled.
const receiveTimeoutMargin = 10 * time.Second

// MessageHandler processes one delivery: nil deletes, an error retries (WithAttempt picks the step), Permanent() goes to the DLQ.
type MessageHandler func(ctx context.Context, delivery Delivery) error

// SQSConsumer consumes messages from an SQS queue.
type SQSConsumer struct {
	mu        sync.Mutex
	closed    bool
	consuming bool
	runErr    error
	runDone   chan struct{}
	client    sqsAPI
	cfg       config.SQSConfig
	name      string
	logger    *slog.Logger
	metrics   MetricsRecorder
	stopCh    chan struct{}
	// pollTimeout ends a stalled receive so it fails into the retry path.
	pollTimeout time.Duration
}

// NewSQSConsumer creates a consumer for cfg.QueueURL, verifying the queue and DLQ at startup; ctx bounds construction only.
func NewSQSConsumer(
	ctx context.Context,
	cfg config.SQSConfig,
	logger *slog.Logger,
	opts ...ConsumerOption,
) (*SQSConsumer, error) {
	client, err := newSQSClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	queueARN, err := verifyQueue(ctx, client, cfg.QueueURL)
	if err != nil {
		return nil, err
	}
	dlqARN, err := verifyQueue(ctx, client, cfg.DLQURL)
	if err != nil {
		return nil, err
	}
	// Quarantining into the source queue would recycle a permanent failure forever.
	if queueARN != "" && queueARN == dlqARN {
		return nil, fmt.Errorf("%w: %s", ErrDLQIsSourceQueue, queueARN)
	}
	return newConsumer(client, cfg, logger, opts...), nil
}

// newConsumer wires an already-built client, so tests can pass a fake.
func newConsumer(client sqsAPI, cfg config.SQSConfig, log *slog.Logger, opts ...ConsumerOption) *SQSConsumer {
	if log == nil {
		log = slog.Default()
	}

	c := &SQSConsumer{
		client:  client,
		cfg:     cfg.WithDefaults(),
		name:    queueName(cfg.QueueURL),
		logger:  log,
		metrics: noopMetrics{},
		stopCh:  make(chan struct{}),
	}
	c.pollTimeout = time.Duration(c.cfg.WaitTimeSeconds)*time.Second + receiveTimeoutMargin
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *SQSConsumer) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Consume long-polls until ctx ends or Close; visibility is never heartbeated, so handlers must finish within VisibilityTimeout.
func (c *SQSConsumer) Consume(ctx context.Context, handler MessageHandler) (retErr error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrConsumerClosed
	}
	if c.consuming {
		c.mu.Unlock()
		return ErrAlreadyConsuming
	}
	c.consuming = true
	c.runErr = nil
	runDone := make(chan struct{})
	c.runDone = runDone
	c.mu.Unlock()

	sem := make(chan struct{}, c.cfg.ConsumerConcurrency)
	var wg sync.WaitGroup

	defer func() {
		c.logger.Info("Consumer stopping", "queue", c.name, "reason", retErr)
		wg.Wait()
		c.mu.Lock()
		c.consuming = false
		c.runErr = retErr
		c.mu.Unlock()
		close(runDone)
	}()

	// Close must interrupt an in-flight long poll rather than wait it out.
	pollCtx, stopPolling := context.WithCancel(ctx)
	defer stopPolling()
	go func() {
		select {
		case <-pollCtx.Done():
		case <-c.stopCh:
			stopPolling()
		}
	}()

	c.logger.Info("Consumer started", "queue", c.name, "concurrency", c.cfg.ConsumerConcurrency)

	failures := 0
	for {
		slots, err := c.reserve(ctx, sem)
		if err != nil {
			return err
		}

		messages, receivedAt, err := c.receive(pollCtx, slots)
		if err != nil {
			release(sem, slots)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if c.isClosed() {
				return ErrConsumerClosed
			}
			failures++
			// Consume never returns while receives fail, so health checks read the retry state.
			c.setRunErr(fmt.Errorf("receive failed after %d attempt(s): %w", failures, err))
			c.logger.Warn("Receive failed, retrying", "queue", c.name, "attempt", failures, "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-c.stopCh:
				return ErrConsumerClosed
			case <-time.After(receiveBackoff(failures)):
			}
			continue
		}
		failures = 0
		c.setRunErr(nil)

		// A surplus message would block on the semaphore forever; it returns when its visibility lapses.
		if len(messages) > slots {
			c.logger.Error("Received more messages than reserved",
				"queue", c.name, "messages", len(messages), "slots", slots)
			messages = messages[:slots]
		}

		release(sem, slots-len(messages))
		for _, message := range messages {
			wg.Add(1)
			go func(m types.Message) {
				defer wg.Done()
				defer func() { <-sem }()
				c.processMessage(ctx, m, receivedAt, handler)
			}(message)
		}
	}
}

// reserve blocks for one handler slot, then takes any others already free.
func (c *SQSConsumer) reserve(ctx context.Context, sem chan struct{}) (int, error) {
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-c.stopCh:
		return 0, ErrConsumerClosed
	}

	slots := 1
	for slots < c.cfg.MaxNumberOfMessages {
		select {
		case sem <- struct{}{}:
			slots++
		default:
			return slots, nil
		}
	}
	return slots, nil
}

// release hands back slots a receive did not use.
func release(sem chan struct{}, n int) {
	for range n {
		<-sem
	}
}

// receive long-polls for up to max messages, returning the arrival time visibility is measured from.
func (c *SQSConsumer) receive(ctx context.Context, max int) ([]types.Message, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, c.pollTimeout)
	defer cancel()

	out, err := c.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(c.cfg.QueueURL),
		MaxNumberOfMessages: count(max),
		WaitTimeSeconds:     count(c.cfg.WaitTimeSeconds),
		// Always passed so an out-of-band queue cannot fall back to the 30s SQS default.
		VisibilityTimeout:           seconds(c.cfg.VisibilityTimeout),
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameApproximateReceiveCount},
		MessageAttributeNames:       []string{correlationAttribute},
	})
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %v", ErrReceiveFailed, err)
	}
	return out.Messages, time.Now(), nil
}

// processMessage runs the handler and settles the message on its outcome.
func (c *SQSConsumer) processMessage(ctx context.Context, m types.Message, receivedAt time.Time, handler MessageHandler) {
	delivery := deliveryFrom(m, receivedAt)
	log := c.logger.With(
		"messageId", delivery.MessageID,
		"correlationId", delivery.CorrelationID,
		"receiveCount", delivery.ReceiveCount,
	)

	// Propagate the correlation ID so handler logs line up with the publishing request.
	if delivery.CorrelationID != "" {
		ctx = logger.AddCorrelationID(ctx, delivery.CorrelationID)
	}

	log.Debug("Processing message")

	start := time.Now()
	err := invokeHandler(ctx, log, delivery, handler)
	duration := time.Since(start)

	// Settle on a detached context so a shutdown mid-handler still releases the message.
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()

	var outcome string
	var settleErr error
	switch {
	case err == nil:
		outcome = OutcomeSuccess
		settleErr = c.delete(settleCtx, m)

	case ctx.Err() != nil:
		// Shutdown: hand the message straight back without spending a ladder step.
		log.Info("Returning message due to shutdown", "error", err)
		outcome = OutcomeRequeued
		settleErr = c.changeVisibility(settleCtx, m, 0)

	case errors.Is(err, ErrPermanent):
		log.Warn("Permanent failure, sending to DLQ", "error", err)
		outcome = OutcomeDLQ
		settleErr = c.quarantine(settleCtx, log, m, delivery)

	default:
		delay := c.retryDelay(delivery, err)
		log.Warn("Handler failed, backing off", "error", err, "delay", delay)
		outcome = OutcomeRetry
		// With no ladder the queue's visibility timeout is the back-off; zero would spin the message.
		if delay > 0 {
			settleErr = c.changeVisibility(settleCtx, m, delay)
		}
	}

	if settleErr != nil {
		log.Error("Failed to settle message", "intended", outcome, "error", settleErr)
		outcome = OutcomeSettleFailed
	}
	c.metrics.RecordConsume(c.name, outcome, duration)
}

// invokeHandler calls the handler, turning a panic into a transient error so the message still settles.
func invokeHandler(ctx context.Context, log *slog.Logger, delivery Delivery, handler MessageHandler) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("Handler panicked", "panic", r, "stack", string(debug.Stack()))
			err = fmt.Errorf("handler panic: %v", r)
		}
	}()
	return handler(ctx, delivery)
}

// retryDelay picks the ladder step from the reported attempt or receive count, capped by the SQS ceiling left since receive.
func (c *SQSConsumer) retryDelay(delivery Delivery, err error) time.Duration {
	if len(c.cfg.RetryDelays) == 0 {
		return 0
	}

	step, ok := AttemptOf(err)
	if !ok {
		step = delivery.ReceiveCount
	}
	step = min(max(step, 1), len(c.cfg.RetryDelays))

	delay := jittered(c.cfg.RetryDelays[step-1], c.cfg.RetryJitter)
	remaining := config.MaxVisibilityTimeout - time.Since(delivery.ReceivedAt)
	return max(min(delay, remaining), 0)
}

// jittered randomly shortens delay by up to the jitter fraction (0 to 1), never past the ceiling.
func jittered(delay time.Duration, jitter float64) time.Duration {
	if jitter <= 0 || delay <= 0 {
		return delay
	}
	if jitter > 1 {
		jitter = 1
	}
	return delay - time.Duration(randFloat64()*jitter*float64(delay))
}

// receiveBackoff returns the delay before receive attempt n: exponential, capped, plus up to 25% jitter.
func receiveBackoff(attempt int) time.Duration {
	delay := receiveInitialDelay
	for i := 1; i < attempt && delay < receiveMaxDelay; i++ {
		delay *= 2
	}
	if delay > receiveMaxDelay {
		delay = receiveMaxDelay
	}
	return delay + time.Duration(randFloat64()*0.25*float64(delay))
}

// quarantine copies the body (tagged with its source id) to the DLQ, then deletes the source; it fails only if the copy was not sent.
func (c *SQSConsumer) quarantine(ctx context.Context, log *slog.Logger, m types.Message, delivery Delivery) error {
	attributes := make(map[string]types.MessageAttributeValue, 2)
	if delivery.CorrelationID != "" {
		attributes[correlationAttribute] = stringAttribute(delivery.CorrelationID)
	}
	if delivery.MessageID != "" {
		attributes[sourceIDAttribute] = stringAttribute(delivery.MessageID)
	}

	if _, err := c.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:          aws.String(c.cfg.DLQURL),
		MessageBody:       m.Body,
		MessageAttributes: attributes,
	}); err != nil {
		return fmt.Errorf("send to DLQ: %w", err)
	}

	if err := c.delete(ctx, m); err != nil {
		log.Error("Message copied to the DLQ but not deleted from the source", "error", err)
	}
	return nil
}

// delete removes a settled message from the queue.
func (c *SQSConsumer) delete(ctx context.Context, m types.Message) error {
	if _, err := c.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(c.cfg.QueueURL),
		ReceiptHandle: m.ReceiptHandle,
	}); err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	return nil
}

// changeVisibility hides the message for delay before it is redelivered.
func (c *SQSConsumer) changeVisibility(ctx context.Context, m types.Message, delay time.Duration) error {
	if _, err := c.client.ChangeMessageVisibility(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(c.cfg.QueueURL),
		ReceiptHandle:     m.ReceiptHandle,
		VisibilityTimeout: seconds(delay),
	}); err != nil {
		return fmt.Errorf("change visibility to %s: %w", delay, err)
	}
	return nil
}

// setRunErr records why deliveries are not flowing, or nil once they are.
func (c *SQSConsumer) setRunErr(err error) {
	c.mu.Lock()
	c.runErr = err
	c.mu.Unlock()
}

// ConsumptionError reports why messages are not being consumed, nil while they flow or after a clean shutdown.
func (c *SQSConsumer) ConsumptionError() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil
	}
	// An idle consumer looks the same as one whose Consume never ran, so only this reveals it.
	if c.runDone == nil {
		return ErrNotConsuming
	}
	if errors.Is(c.runErr, context.Canceled) || errors.Is(c.runErr, context.DeadlineExceeded) {
		return nil
	}
	return c.runErr
}

// Close stops consuming and waits for Consume to drain; calling it from a handler deadlocks.
func (c *SQSConsumer) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	runDone := c.runDone
	c.mu.Unlock()

	// Only one caller gets past the closed gate, so this closes exactly once.
	close(c.stopCh)

	// Wait for an active Consume to drain in-flight handlers.
	if runDone != nil {
		<-runDone
	}
	return nil
}
