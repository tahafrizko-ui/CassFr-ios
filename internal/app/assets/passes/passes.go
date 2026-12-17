package passes

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/kartFr/Asset-Reuploader/internal/app/config"
	"github.com/kartFr/Asset-Reuploader/internal/app/context"
	"github.com/kartFr/Asset-Reuploader/internal/app/progress"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
	"github.com/kartFr/Asset-Reuploader/internal/app/response"
	"github.com/kartFr/Asset-Reuploader/internal/retry"
	"github.com/kartFr/Asset-Reuploader/internal/roblox/monetize"
	"github.com/kartFr/Asset-Reuploader/internal/taskqueue"
)

func GamePass(ctx *context.Context, r *request.Request) { run(ctx, r, true) }

func DevProduct(ctx *context.Context, r *request.Request) { run(ctx, r, false) }

func owner(r *request.Request) string {
	if r.IsGroup {
		return fmt.Sprintf("group %d", r.CreatorID)
	}
	return fmt.Sprintf("user %d", r.CreatorID)
}

func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func run(ctx *context.Context, r *request.Request, gamePass bool) {
	client := ctx.Client
	logger := ctx.Logger
	pauseController := ctx.PauseController
	resp := ctx.Response

	label, plural := "game pass", "game passes"
	if !gamePass {
		label, plural = "developer product", "developer products"
	}

	total := len(r.IDs)
	var processed progress.Counter
	var notFound, skipped, noIcon int
	var statsMutex sync.Mutex

	infoQueue := taskqueue.New[*monetize.Info](time.Minute, config.GetInt("passes_info_rate", 600))
	createQueue := taskqueue.New[int64](time.Minute, config.GetInt("passes_create_rate", 30))
	extraQueue := taskqueue.New[struct{}](time.Minute, config.GetInt("passes_create_rate", 30))

	logger.Println(fmt.Sprintf("Reuploading %s into universe %d (%s, found automatically from the place).", plural, r.UniverseID, owner(r)))

	var existing map[int64]struct{}
	if gamePass {
		found, err := monetize.UniverseGamePassIDs(client, r.UniverseID)
		if err != nil {
			logger.Warn("Could not list the game passes this game already has, so none will be skipped as already owned: ", err)
		}
		existing = found
	}

	mark := func(index int, format string, args ...any) string {
		return fmt.Sprintf("[%d/%d] ", index, total) + fmt.Sprintf(format, args...)
	}

	fail := func(id int64, name string, err error) {
		n := int(processed.Add(1))
		if name == "" {
			name = label
		}
		logger.Error(mark(n, "Failed %s %s(%d): %v", label, name, id, err))
	}

	retryable := func(queue interface{ Decrement() }, err error) error {
		switch {
		case errors.Is(err, monetize.ErrRateLimited):
			progress.Global.AddRateLimit()
			queue.Decrement()
		case errors.Is(err, monetize.ErrNotAuthorized):
			return &retry.ExitRetry{Err: err}
		default:
			var opErr *net.OpError
			var dnsErr *net.DNSError
			if errors.As(err, &opErr) || errors.As(err, &dnsErr) {
				queue.Decrement()
			}
		}
		return &retry.ContinueRetry{Err: err}
	}

	getInfo := func(id int64) (*monetize.Info, error) {
		res := <-infoQueue.QueueTask(func() (*monetize.Info, error) {
			return retry.Do(retry.NewOptions(retry.Tries(4)), func(try int) (*monetize.Info, error) {
				pauseController.WaitIfPaused()
				if try > 1 {
					infoQueue.Limiter.Wait()
				}

				var info *monetize.Info
				var err error
				if gamePass {
					info, err = monetize.GamePassInfo(client, id)
				} else {
					info, err = monetize.DevProductInfo(client, id)
				}
				if err == nil {
					return info, nil
				}
				if errors.Is(err, monetize.ErrNotFound) {
					return nil, &retry.ExitRetry{Err: err}
				}
				return nil, retryable(infoQueue.Limiter, err)
			})
		})
		return res.Result, res.Error
	}

	getIcon := func(id int64) []byte {
		var icon []byte
		var err error
		if gamePass {
			icon, err = monetize.GamePassIcon(client, id)
		} else {
			icon, err = monetize.DevProductIcon(client, id)
		}
		if err != nil {
			statsMutex.Lock()
			noIcon++
			statsMutex.Unlock()
			return nil
		}
		return icon
	}

	create := func(info *monetize.Info, icon []byte) (int64, error) {
		name := truncate(info.Name, 50)
		if name == "" {
			name = fmt.Sprintf("Copy of %d", info.ID)
		}
		description := truncate(info.Description, 1000)

		res := <-createQueue.QueueTask(func() (int64, error) {
			return retry.Do(retry.NewOptions(retry.Tries(4)), func(try int) (int64, error) {
				pauseController.WaitIfPaused()
				if try > 1 {
					createQueue.Limiter.Wait()
				}

				var newID int64
				var err error
				if gamePass {
					newID, err = monetize.CreateGamePass(client, r.UniverseID, name, description, icon)
				} else {
					price := info.Price
					if !info.HasPrice || price < 1 {
						price = 1
					}
					newID, err = monetize.CreateDevProduct(client, r.UniverseID, name, description, price)
				}
				if err == nil {
					return newID, nil
				}
				if errors.Is(err, monetize.ErrModerated) {
					name, description = "[Censored]", ""
					return 0, &retry.ContinueRetry{Err: err}
				}
				return 0, retryable(createQueue.Limiter, err)
			})
		})
		return res.Result, res.Error
	}

	extra := func(f func() error) error {
		res := <-extraQueue.QueueTask(func() (struct{}, error) {
			return retry.Do(retry.NewOptions(retry.Tries(3)), func(try int) (struct{}, error) {
				pauseController.WaitIfPaused()
				if try > 1 {
					extraQueue.Limiter.Wait()
				}
				if err := f(); err != nil {
					return struct{}{}, retryable(extraQueue.Limiter, err)
				}
				return struct{}{}, nil
			})
		})
		return res.Error
	}

	handle := func(id int64) {
		info, err := getInfo(id)
		if err != nil {
			if errors.Is(err, monetize.ErrNotFound) {
				processed.Add(1)
				statsMutex.Lock()
				notFound++
				statsMutex.Unlock()
				return
			}
			fail(id, "", err)
			return
		}

		if gamePass {
			if _, owned := existing[id]; owned {
				processed.Add(1)
				statsMutex.Lock()
				skipped++
				statsMutex.Unlock()
				return
			}
		}

		icon := getIcon(id)
		newID, err := create(info, icon)
		if err != nil {
			fail(id, info.Name, err)
			return
		}

		resp.AddItem(response.ResponseItem{OldID: id, NewID: newID})

		var notes string
		if gamePass {
			if info.IsForSale && info.HasPrice {
				if err := extra(func() error { return monetize.SetGamePassPrice(client, newID, info.Price, true) }); err != nil {
					notes = fmt.Sprintf(" (price %d could not be set: %v)", info.Price, err)
				} else {
					notes = fmt.Sprintf(" (price %d)", info.Price)
				}
			} else {
				notes = " (off sale, like the original)"
			}
		} else {
			notes = fmt.Sprintf(" (price %d)", max(info.Price, 1))
			if icon != nil {
				if err := extra(func() error { return monetize.SetDevProductIcon(client, r.UniverseID, newID, icon) }); err != nil {
					notes += fmt.Sprintf(" (icon could not be set: %v)", err)
				}
			}
		}
		if icon == nil {
			notes += " (no icon copied)"
		}

		n := int(processed.Add(1))
		logger.Success(mark(n, "%s(%d) -> %d%s", info.Name, id, newID, notes))
	}

	concurrency := config.GetInt("passes_concurrency", 24)
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, id := range r.IDs {
		sem <- struct{}{}
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			defer func() { <-sem }()
			handle(id)
		}(id)
	}
	wg.Wait()

	if notFound > 0 {
		logger.Info(fmt.Sprintf("%d of the numbers found were not %s and were left alone.", notFound, plural))
	}
	if skipped > 0 {
		logger.Info(fmt.Sprintf("%d %s already belong to this game and were left alone.", skipped, plural))
	}
	if noIcon > 0 {
		logger.Warn(fmt.Sprintf("%d %s had no icon that could be copied.", noIcon, plural))
	}
}
