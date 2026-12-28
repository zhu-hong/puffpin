package main

import (
	"fmt"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/puffpin/internal/platform/filedialog"
	"local/puffpin/internal/platform/input"
	"local/puffpin/internal/platform/player"
	catalogapi "local/puffpin/internal/repo/bfzy"
	"local/puffpin/internal/repo/cikeee"
	"local/puffpin/internal/repo/filedownload"
	"local/puffpin/internal/repo/filestore"
	"local/puffpin/internal/repo/remotehttp"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/service"
	"local/puffpin/internal/usecase/adblock"
	"local/puffpin/internal/usecase/bfsearch"
	"local/puffpin/internal/usecase/chat"
	"local/puffpin/internal/usecase/chatfile"
	"local/puffpin/internal/usecase/daily"
	"local/puffpin/internal/usecase/subscription"
	"local/puffpin/internal/usecase/trackpad"
)

const playlistTimeout = 15 * time.Second

type services struct {
	closing       chan struct{}
	adBlock       *adblock.Service
	subscriptions *subscription.Service
	search        *bfsearch.Service
	daily         *daily.Service
	chat          *chat.Hub
	chatFiles     *chatfile.Service
	trackpad      *trackpad.Service
	fileStore     *filestore.Store
	downloader    *chatfile.Downloader
}

func registerServices(app *application.App) (services, error) {
	// 先完成可能失败的文件初始化，再注册绑定和启动后台服务。
	fileStoreRootPath := fileStoreRoot()
	fileStore, err := filestore.NewInstance(fileStoreRootPath, listenPort)
	if err != nil {
		return services{}, fmt.Errorf("准备文件存储失败：%w", err)
	}
	chatFiles, err := chatfile.New(fileStore)
	if err != nil {
		if cleanupErr := fileStore.RemoveInstance(); cleanupErr != nil {
			log.Printf("清理暂存目录失败：%v", cleanupErr)
		}
		return services{}, fmt.Errorf("初始化聊天文件失败：%w", err)
	}
	// 去广告和订阅共用远端文本请求客户端。
	remoteHTTP := remotehttp.New(remotehttp.NewClient(playlistTimeout))
	adblockService := adblock.New(remoteHTTP, player.New(), adblock.WithPlaylistCacheTTL(3*time.Second))
	app.RegisterService(application.NewService(service.NewPlayer(adblockService, app)))

	// 订阅保存官方资源信息和分集，下载时只读本地数据。
	catalog := catalogapi.New(remoteHTTP)
	subscriptionService := subscription.New(
		catalog,
		subscriptions.NewStore(subscriptionStorePath()),
	)
	dialogs := filedialog.New(app)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", listenPort)
	app.RegisterService(application.NewService(service.NewSubscription(subscriptionService, baseURL, dialogs.Playlist)))

	// 聊天室是单进程内存房间：连接、成员和消息都不落盘，重启即空。
	chatHub := chat.NewHub(20)

	downloader := chatfile.NewDownloader(filedownload.NewSource(), filedownload.NewSink())
	downloader.SetListener(func(download chatfile.Download) {
		app.Event.Emit("chat:download", service.NewDownloadEvent(download))
	})
	app.RegisterService(application.NewService(service.NewFile(chatFiles, downloader, dialogs, fileStoreRootPath)))

	// 触摸板只在辅助功能权限检查通过后才运行；启动时不主动弹系统授权框。
	trackpadInput := input.New()
	trackpadService := trackpad.New(trackpadInput)
	if _, err := trackpadService.Refresh(); err != nil {
		log.Printf("trackpad permission refresh failed: %v", err)
	}
	app.RegisterService(application.NewService(service.NewTrackpad(trackpadInput)))

	return services{
		closing:       make(chan struct{}),
		adBlock:       adblockService,
		subscriptions: subscriptionService,
		search:        bfsearch.New(catalog),
		daily:         daily.New(cikeee.NewSource(), cikeee.NewCache(configFilePath("daily"))),
		chat:          chatHub,
		chatFiles:     chatFiles,
		trackpad:      trackpadService,
		fileStore:     fileStore,
		downloader:    downloader,
	}, nil
}
