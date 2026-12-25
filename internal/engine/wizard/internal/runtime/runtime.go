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

var ErrNobody = proclist.ErrNotRunning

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
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
	IsRunning(
		process domainRuntime.ProcessID,
	) bool
	IsTaken(
		pid int,
	) bool
	Identify(
		pid int,
	) (domainRuntime.ProcessID, error)
	BeganAt(
		pid int,
	) (time.Time, error)
	TakenSince(
		pid int,
	) (time.Time, error)
	Successors(
		process domainRuntime.Process,
	) ([]Entry, error)
	PlacesOf(
		pid int,
	) []string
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
	return process.New(ctx, config, r.familyOf(config), r.list.Identify, r.Program, killPatience)
}

func (r *runtime) familyOf(
	config *Config,
) domainRuntime.Family {
	return domainRuntime.Family{
		Own:       config.Own,
		IsBrowser: r.browser.IsNamedIn(strings.Join(config.Command, " "), config.Own),
	}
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
	return end(ctx, r.Program(process), patience)
}

func end(
	ctx context.Context,
	running Program,
	patience time.Duration,
) error {
	err := signalled(ctx, running, domainstep.SignalKindGraceful, patience)
	running.Look()
	if running.Left() == nil {
		return nil
	}
	killErr := signalled(context.WithoutCancel(ctx), running, domainstep.SignalKindKill, killPatience)
	if killErr == nil || errors.Is(killErr, ErrNotRunning) {
		return nil
	}
	return errors.Join(err, killErr)
}

func signalled(
	ctx context.Context,
	running Program,
	kind domainstep.SignalKind,
	patience time.Duration,
) error {
	bound, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	if err := running.Signal(bound, kind); err != nil {
		return err
	}
	return running.AwaitEnd(ctx, patience)
}

func (r *runtime) Living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	if !process.IsIdentified() {
		return nil
	}
	running := r.Program(process)
	running.Look()
	return running.Left()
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
	if err != nil {
		return !errors.Is(err, ErrNobody)
	}
	return r.list.IsRunning(process)
}

func (r *runtime) Identify(
	pid int,
) (domainRuntime.ProcessID, error) {
	return r.list.Identify(pid)
}

func (r *runtime) BeganAt(
	pid int,
) (time.Time, error) {
	return r.list.BeganAt(pid)
}

func (r *runtime) TakenSince(
	pid int,
) (time.Time, error) {
	return r.list.TakenSince(pid)
}

func (r *runtime) Successors(
	process domainRuntime.Process,
) ([]Entry, error) {
	later, err := r.list.Successors(process)
	if err != nil {
		return nil, err
	}
	return r.list.Describe(later), nil
}

func (r *runtime) PlacesOf(
	pid int,
) []string {
	return proclist.PlacesOf(pid)
}

func (r *runtime) Running(
	ctx context.Context,
) ([]Entry, error) {
	return r.list.List(ctx)
}
