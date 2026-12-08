package keystore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/config"
)

// local exclui também as goroutines do mesmo processo, com a ordem que o
// detector de corrida enxerga (flock não entra nela); um canal por API.
var local sync.Map

// lockWait é o tempo máximo de espera pela trava; trocável em teste.
var lockWait = 30 * time.Second

// Lock trava a credencial da API entre processos (CLI e servidores MCP da
// mesma pessoa; SPEC-008-29). O arquivo da trava fica vazio, nunca tem
// segredo, e o sistema solta a trava quando o processo morre. Espera até
// lockWait ou o fim de ctx. Duas travas da mesma API no mesmo processo
// também se excluem: quem já tem a trava usa as funções sem trava.
func Lock(ctx context.Context, api string) (unlock func(), err error) {
	dir := filepath.Join(config.ConfigDir(), "openapi", "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("trava do login de %s: %w", api, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, api+".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("trava do login de %s: %w", api, err)
	}
	ctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	busy := fmt.Errorf("outro processo está gravando ou renovando o login de %s (trava ocupada); tente de novo", api)
	sem, _ := local.LoadOrStore(api, make(chan struct{}, 1))
	select {
	case sem.(chan struct{}) <- struct{}{}:
	case <-ctx.Done():
		f.Close()
		return nil, busy
	}
	release := func() { f.Close(); <-sem.(chan struct{}) }
	for {
		ok, err := tryLock(f)
		if ok {
			return func() { unlockFile(f); release() }, nil
		}
		if err != nil {
			release()
			return nil, fmt.Errorf("trava do login de %s: %w", api, err)
		}
		select {
		case <-ctx.Done():
			release()
			return nil, busy
		case <-time.After(50 * time.Millisecond):
		}
	}
}
