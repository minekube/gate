//go:build !musl

package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/vivianite"
	vialite "go.minekube.com/vialite"
)

// vialiteRuntime makes ViaLite look like every other engine.
type vialiteRuntime struct {
	*vialite.Server
}

func (r *viaManagedRunner) newViaLite() (viaRuntime, error) {
	opts, err := r.vialiteOptions()
	if err != nil {
		return nil, err
	}
	server, err := vialite.New(opts)
	if err != nil {
		return nil, err
	}
	return vialiteRuntime{server}, nil
}

func (r vialiteRuntime) AddBackend(ctx context.Context, backend viaBackend) (string, error) {
	address, err := r.Server.AddBackend(ctx, vialite.Backend{
		Name:       backend.Name,
		Address:    backend.Address,
		Version:    backend.Version,
		Forwarding: vialite.ForwardingMode(backend.Forwarding),
	})
	return address, vialiteError(err)
}

func (r vialiteRuntime) RemoveBackend(ctx context.Context, name string) error {
	return vialiteError(r.Server.RemoveBackend(ctx, name))
}

// vialiteError gives the errors that Gate handles the meaning that they have for
// every engine.
func vialiteError(err error) error {
	for own, common := range map[error]error{
		vialite.ErrDynamicBackendsUnsupported: errViaBackendsUnsupported,
		vialite.ErrDynamicBackendsExhausted:   vivianite.ErrBackendsExhausted,
		vialite.ErrBackendNotFound:            vivianite.ErrNoSuchBackend,
	} {
		if errors.Is(err, own) {
			return fmt.Errorf("%w: %w", common, err)
		}
	}
	return err
}

func (r *viaManagedRunner) vialiteOptions() (vialite.Options, error) {
	opts := vialite.Options{
		Mode:                   viaMode(r.cfg.Via.Mode, runtime.GOOS, r.cfg.Via.LibraryPath),
		Bind:                   r.cfg.Via.Bind,
		LibraryPath:            r.cfg.Via.LibraryPath,
		BinaryPath:             r.cfg.Via.BinaryPath,
		Version:                r.cfg.Via.Version,
		Mirror:                 r.cfg.Via.Mirror,
		Offline:                r.cfg.Via.Offline,
		Logger:                 r.vialiteLogger(),
		AllowDynamicBackends:   true,
		MaxDynamicBackends:     r.cfg.Via.MaxDynamicBackends,
		DynamicBackendMemoryMB: r.cfg.Via.DynamicBackendMemoryMB,
		// One allocator for every dynamically allocated loopback listener in
		// this process: the runtime reserves each dynamic backend's address here
		// instead of allocating from a second range, so Gate's per-join bridges
		// and the runtime's backends can never name the same port and neither
		// ever draws from the kernel's ephemeral range (kanban t_6199659e).
		ReserveLoopbackAddress: r.reserveRuntimeLoopbackAddress,
		Backends:               make([]vialite.Backend, 0, len(r.cfg.Servers)),
	}
	for name, addr := range r.cfg.Servers {
		opts.Backends = append(opts.Backends, vialite.Backend{
			Name:       name,
			Address:    addr,
			Forwarding: vialite.ForwardingMode(viaForwarding(r.cfg.Forwarding.Mode)),
		})
	}
	return opts, nil
}

// vialiteLogger is the logger handed to the ViaLite runtime. The runtime logs one
// "resolved runtime" line per start naming the artifact version and where it
// came from (download, cache, embedded, local path). The handler remembers that
// version, so a runtime-death diagnostic can name the artifact that died instead of
// only the configured pin (which is empty for the default "latest" setup).
func (r *viaManagedRunner) vialiteLogger() *slog.Logger {
	if r.resolution == nil {
		return r.logger()
	}
	return slog.New(viaResolutionHandler{Handler: slog.Default().Handler(), resolution: r.resolution}).
		With("component", string(config.ViaEngineViaLite))
}

// viaResolvedRuntimeMessage is the message the runtime module logs once per start
// naming the runtime artifact it resolved.
const viaResolvedRuntimeMessage = "vialite: resolved runtime"

// viaResolutionHandler passes every log record through unchanged and, for the
// "vialite: resolved runtime" record, remembers its version attribute.
type viaResolutionHandler struct {
	slog.Handler
	resolution *viaRuntimeResolution
}

func (h viaResolutionHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Message == viaResolvedRuntimeMessage {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "version" {
				h.resolution.recordVersion(attr.Value.String())
				return false
			}
			return true
		})
	}
	return h.Handler.Handle(ctx, record)
}

func (h viaResolutionHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return viaResolutionHandler{Handler: h.Handler.WithAttrs(attrs), resolution: h.resolution}
}

func (h viaResolutionHandler) WithGroup(name string) slog.Handler {
	return viaResolutionHandler{Handler: h.Handler.WithGroup(name), resolution: h.resolution}
}

func viaMode(mode, goos, libraryPath string) vialite.Mode {
	if mode == "" {
		return vialite.ModeSubprocess
	}
	if goos == "windows" && libraryPath == "" && mode == "embedded" {
		return vialite.ModeSubprocess
	}
	switch mode {
	case "embedded":
		return vialite.ModeEmbedded
	default:
		return vialite.ModeSubprocess
	}
}
