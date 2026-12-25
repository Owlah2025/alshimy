// Package queue wraps asynq (Redis-backed job queue) client/server setup
// shared by the API (enqueues jobs) and the worker (consumes them).
package queue

import (
	"context"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	redis "github.com/redis/go-redis/v9"
)

// Job type names, colon-namespaced per asynq convention so later job types don't
// collide.
const (
	TypeMediaScan      = "media:scan"
	TypeMediaTranscode = "media:transcode"
	// TypeMediaPublish copies a validated audio file, PDF or image to the
	// public bucket and marks it ready (spec 002, T008).
	TypeMediaPublish = "media:publish"
)

// DefaultQueueName is the queue of everything that takes seconds. A test that
// looks into the queue takes the name from here, not from a second literal that
// can drift.
const DefaultQueueName = "default"

// VideoQueueName is the queue of films, which take hours: a row of them must
// never hold up a sound file (spec 005).
const VideoQueueName = "video"

type ServerOptions struct {
	ErrorHandler    asynq.ErrorHandler
	HealthCheckFunc func(error)
	Logger          asynq.Logger
}

func (c *Connection) NewServer(options ServerOptions) *asynq.Server {
	return asynq.NewServer(
		c.asynqOptions(),
		asynq.Config{
			Concurrency:     10,
			ErrorHandler:    options.ErrorHandler,
			HealthCheckFunc: options.HealthCheckFunc,
			Logger:          options.Logger,
			Queues: map[string]int{
				DefaultQueueName: 1,
			},
		},
	)
}

// ErrNotYet is what the job of a film answers when it came before its turn, or
// while the disk has no room for the film. It is no failure: the job comes back
// after NotYetDelay, keeps all its tries and is not written into the log.
var ErrNotYet = errors.New("it is not the turn of this film yet")

// NotYetDelay is how long a job that came too early stays away. So the next
// film starts within a minute after the one before it.
const NotYetDelay = time.Minute

// NewVideoServer serves the queue of films and nothing else, with a place for
// each film that may be prepared at the same time. A queue inside the other
// server would have a weight and no limit, and ten waiting films would take the
// ten places from every sound file.
func (c *Connection) NewVideoServer(options ServerOptions, places int) *asynq.Server {
	return asynq.NewServer(c.asynqOptions(), videoConfig(options, places))
}

func videoConfig(options ServerOptions, places int) asynq.Config {
	return asynq.Config{
		Concurrency: places,
		// Long enough to take away what a film that was stopped has stored.
		ShutdownTimeout: 30 * time.Second,
		Queues:          map[string]int{VideoQueueName: 1},
		IsFailure:       func(err error) bool { return err != nil && !errors.Is(err, ErrNotYet) },
		RetryDelayFunc: func(tries int, err error, task *asynq.Task) time.Duration {
			if errors.Is(err, ErrNotYet) {
				return NotYetDelay
			}
			return asynq.DefaultRetryDelayFunc(tries, err, task)
		},
		// asynq tells its handler about every error, also about one that is no failure.
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
			if options.ErrorHandler != nil && !errors.Is(err, ErrNotYet) {
				options.ErrorHandler.HandleError(ctx, task, err)
			}
		}),
		HealthCheckFunc: options.HealthCheckFunc,
		Logger:          options.Logger,
	}
}

type discardRedisLogger struct{}

func (discardRedisLogger) Printf(context.Context, string, ...interface{}) {}

// SuppressRedisInternalLogs removes go-redis's free-form dependency messages.
// Worker-owned health and dispatch callbacks remain the structured operational
// record and intentionally exclude raw addresses and error text.
func SuppressRedisInternalLogs() { redis.SetLogger(discardRedisLogger{}) }
