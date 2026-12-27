package main

import (
	catalogapi "local/puffpin/internal/repo/bfzy"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/puffpin/internal/platform/filesaver"
	"local/puffpin/internal/platform/input"
	"local/puffpin/internal/platform/player"
	"local/puffpin/internal/repo/filedownload"
	"local/puffpin/internal/repo/filestore"
	speedstore "local/puffpin/internal/repo/linespeed"
	"local/puffpin/internal/repo/remotehttp"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/service"
	"local/puffpin/internal/usecase/adblock"
	"local/puffpin/internal/usecase/chat"
	"local/puffpin/internal/usecase/chatfile"
	"local/puffpin/internal/usecase/linespeed"
	"local/puffpin/internal/usecase/subscription"
	"local/puffpin/internal/usecase/trackpad"
)

const playlistTimeout = 15 * time.Second

type services struct {
	lineSpeed     *linespeed.Service
	adBlock       *adblock.Service
	subscriptions *subscription.Service
	chat          *chat.Hub
	chatFiles     *chatfile.Service
	trackpad      *trackpad.Service
	fileStore     *filestore.Store
	downloader    *chatfile.Downloader
}

func registerServices(app *application.App) services {
	// 去广告和订阅共用远端文本请求客户端。
	remoteHTTP := remotehttp.New(remotehttp.NewClient(playlistTimeout))
	adblockService := adblock.New(remoteHTTP, player.New(), adblock.WithPlaylistCacheTTL(3*time.Second))
	app.RegisterService(application.NewService(service.NewPlayer(adblockService, app)))

	// 订阅保存官方资源信息和分集，下载时只读本地数据。
	subscriptionService := subscription.New(
		catalogapi.New(remoteHTTP),
		subscriptions.NewStore(subscriptionStorePath()),
		filesaver.New(),
	)

	// 聊天室是单进程内存房间：连接、成员和消息都不落盘，重启即空。
	chatHub := chat.NewHub(20)

	// 共享文件：元数据在内存；已完成内容持久缓存，上传中的暂存放在本进程目录。
	fileStoreRootPath := fileStoreRoot()
	fileStore, fileErr := filestore.NewInstance(fileStoreRootPath, listenPort)
	if fileErr != nil {
		log.Fatalf("failed to prepare file store: %v", fileErr)
	}
	chatFiles, chatFilesErr := chatfile.New(fileStore)
	if chatFilesErr != nil {
		log.Fatalf("failed to prepare chat files: %v", chatFilesErr)
	}
	downloader := chatfile.NewDownloader(filedownload.NewSource(), filedownload.NewSink())
	downloader.SetListener(func(download chatfile.Download) {
		app.Event.Emit("chat:download", service.NewDownloadEvent(download))
	})
	app.RegisterService(application.NewService(service.NewFile(chatFiles, downloader, app, fileStoreRootPath)))

	// 触摸板只在辅助功能权限检查通过后才运行；启动时不主动弹系统授权框。
	trackpadInput := input.New()
	trackpadService := trackpad.New(trackpadInput)
	if _, err := trackpadService.Refresh(); err != nil {
		log.Printf("trackpad permission refresh failed: %v", err)
	}
	app.RegisterService(application.NewService(service.NewTrackpad(trackpadInput)))

	return services{
		lineSpeed:     linespeed.New(remotehttp.NewLineProbe().Measure, speedstore.Store{Path: configFilePath("bf-speed.json")}),
		adBlock:       adblockService,
		subscriptions: subscriptionService,
		chat:          chatHub,
		chatFiles:     chatFiles,
		trackpad:      trackpadService,
		fileStore:     fileStore,
		downloader:    downloader,
	}
}
