package media

import (
	"context"
	"errors"
	"time"
)

// A film is worked on for hours, so its claim is short and renewed by the work
// itself: when a worker is killed, the film is somebody else's again within
// minutes, and a film that was removed is let go of at the next renewal (spec
// 005, research R4). Every other kind keeps one claim that outlives its work.
const (
	filmClaimLease   = 3 * time.Minute
	filmClaimRenewal = 30 * time.Second
)

// errClaimLost stops work whose film was removed or belongs to another worker.
var errClaimLost = errors.New("the claim on this film is lost")

// keepClaim renews a claim until release is called. The context that it returns
// ends with errClaimLost when the claim is gone. A database that does not
// answer once stops nothing: whoever finishes the work proves the claim again.
func keepClaim(ctx context.Context, every time.Duration, renew func(context.Context) (bool, error)) (context.Context, func()) {
	working, stop := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-working.Done():
				return
			case <-ticker.C:
			}
			if mine, err := renew(working); err == nil && !mine {
				stop(errClaimLost)
				return
			}
		}
	}()
	return working, func() {
		stop(context.Canceled)
		<-done
	}
}
