package runtime

import (
	"context"
	"errors"
	stdruntime "runtime"
	"slices"
	"strings"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type (
	Process = process.Process
	Config  = models.Config
	Entry   = proclist.Entry
	Program = program.Program
)

const killPatience = 5 * time.Second

type Runtime interface {
	Start(
		ctx context.Context,
		config *Config,
	) (Process, error)
	Program(
		process domainRuntime.Process,
	) Program
	End(
		ctx context.Context,
		process domainRuntime.Process,
		patience time.Duration,
	) error
	IsRunning(
		process domainRuntime.ProcessID,
	) bool
	IsTaken(
		pid int,
	) bool
	Running(
		ctx context.Context,
	) ([]Entry, error)
}

func NewConfig(
	command []string,
) *Config {
	return models.NewConfig(command)
}

type runtime struct {
	list    proclist.Proclist
	browser browser.Browser
	ticker  Ticker
}

func New(
	ticker Ticker,
) (Runtime, error) {
	return newForOS(stdruntime.GOOS, ticker)
}

func newForOS(
	os string,
	ticker Ticker,
) (Runtime, error) {
	if !slices.Contains([]string{"darwin", "linux", "windows"}, os) {
		return nil, ErrUnsupportedOS
	}
	return &runtime{list: proclist.New(), browser: browser.New(), ticker: ticker}, nil
}

func (r *runtime) Start(
	ctx context.Context,
	config *Config,
) (Process, error) {
	return process.New(ctx, config, r.familyOf(config), r.list.Identify, r.Program)
}

func (r *runtime) familyOf(
	config *Config,
) domainRuntime.Family {
	family := domainRuntime.Family{Own: config.Own}
	word, _ := command.First(strings.Join(config.Command, " "))
	program, isFound := command.Program(word)
	family.IsBrowser = isFound && r.browser.Is(Entry{Path: program}, config.Own)
	return family
}

func (r *runtime) Program(
	process domainRuntime.Process,
) Program {
	return program.New(r.list, r.browser, r.ticker, process)
}

func (r *runtime) End(
	ctx context.Context,
	process domainRuntime.Process,
	patience time.Duration,
) error {
	running := r.Program(process)
	err := signalled(ctx, running, domainstep.SignalKindGraceful, patience)
	if running.Left() == nil {
		return nil
	}
	killErr := signalled(context.WithoutCancel(ctx), running, domainstep.SignalKindKill, killPatience)
	if killErr != nil {
		return errors.Join(err, killErr)
	}
	return nil
}

func signalled(
	ctx context.Context,
	running Program,
	kind domainstep.SignalKind,
	patience time.Duration,
) error {
	if err := running.Signal(kind); err != nil {
		return err
	}
	return running.AwaitEnd(ctx, patience)
}

func (r *runtime) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	return r.list.IsRunning(process)
}

func (r *runtime) IsTaken(
	pid int,
) bool {
	process, err := r.list.Identify(pid)
	return err == nil && r.list.IsRunning(process)
}

func (r *runtime) Running(
	ctx context.Context,
) ([]Entry, error) {
	return r.list.List(ctx)
}
