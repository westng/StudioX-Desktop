package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/westng/StudioX-Desktop/internal/cache"
	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/cloud"
	"github.com/westng/StudioX-Desktop/internal/diagnostics"
	"github.com/westng/StudioX-Desktop/internal/media"
	"github.com/westng/StudioX-Desktop/internal/service"
	"github.com/westng/StudioX-Desktop/internal/syncer"
	"github.com/westng/StudioX-Desktop/platform"
	"github.com/westng/StudioX-Desktop/platform/ports"
	"github.com/westng/StudioX-Desktop/ui"
)

const (
	defaultMediaCacheCapacity int64 = 2 << 30
	mediaRangeBlockSize       int64 = 4 << 20
)

func main() {
	mygo.App.SetName(ui.AppDisplayName)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	applicationService, err := newService()
	if err != nil {
		log.Fatal("StudioX could not initialize secure storage or media cache")
	}
	if err := ui.Run(applicationService); err != nil {
		log.Fatal("StudioX desktop application failed")
	}
}

func newService() (ui.Service, error) {
	baseURL := os.Getenv("STUDIOX_CLOUD_BASE_URL")
	if baseURL == "" {
		baseURL = os.Getenv("APP_URL")
	}
	if baseURL == "" {
		return nil, nil
	}

	vault := platform.HostCredentialStore()
	if readiness, ok := vault.(interface{ Ready() bool }); !ok || !readiness.Ready() {
		return nil, nil
	}

	credentialStore, err := ports.NewCloudCredentialsStore(vault)
	if err != nil {
		return nil, err
	}
	tokens := cloud.NewSessionCredentials()
	client, err := cloud.NewClient(baseURL, nil, tokens)
	if err != nil {
		return nil, err
	}
	auth, err := cloud.NewAuthService(client, tokens, credentialStore)
	if err != nil {
		return nil, err
	}
	authorizedCatalog := catalog.NewStore()
	catalogSync, err := syncer.New(client, authorizedCatalog)
	if err != nil {
		return nil, err
	}
	cacheKeys, err := ports.NewCacheKeyProvider(vault)
	if err != nil {
		return nil, err
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	blocks, err := cache.NewDisk(filepath.Join(cacheRoot, "StudioX", "Desktop", "Media"), defaultMediaCacheCapacity, cacheKeys)
	if err != nil {
		return nil, err
	}
	tickets, err := cloud.NewTicketLeaseProvider(client, authorizedCatalog)
	if err != nil {
		_ = blocks.Close()
		return nil, err
	}
	reader, err := media.NewReader(
		tickets,
		media.HTTPRangeSource{Client: &http.Client{Timeout: 90 * time.Second}},
		blocks,
		tickets,
		mediaRangeBlockSize,
	)
	if err != nil {
		_ = blocks.Close()
		return nil, err
	}
	return service.New(
		auth,
		client,
		catalogSync,
		authorizedCatalog,
		diagnostics.New("", 256),
		platform.HostFileSystem(),
		reader,
		defaultMountPoint(),
		blocks,
	)
}

func defaultMountPoint() string {
	if configured := strings.TrimSpace(os.Getenv("STUDIOX_MOUNT_POINT")); configured != "" {
		return configured
	}
	if runtime.GOOS == "windows" {
		return "S:"
	}
	return ""
}
