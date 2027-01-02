package handlers

import "github.com/gin-gonic/gin"

// These routes operate on the host. A companion forwards exactly the same
// method/path pairs to the host, where the existing JWT middleware runs.
// Version checks and updates are deliberately local to each deployment.
func ManagementRoutes(group *gin.RouterGroup, forward gin.HandlerFunc) {
	routes := []struct {
		method, path string
		handler      gin.HandlerFunc
	}{
		{"GET", "/check", GetEnvironmentCheck},
		{"GET", "/app-config", GetAppConfig},
		{"GET", "/host-info", GetHostInfo},
		{"GET", "/host/metrics", GetHostMetrics},
		{"PUT", "/app-config", UpdateAppConfig},
		{"GET", "/config", GetConfig},
		{"PUT", "/config", UpdateConfig},
		{"POST", "/restart", RestartService},
		{"GET", "/status", GetServiceStatus},
		{"GET", "/gpu/monitor", GetGPUMonitor},
		{"GET", "/system-settings", GetSystemSettings},
		{"PUT", "/system-settings/title", UpdateSystemTitle},
		{"PUT", "/system-settings/account", UpdateAdminAccount},

		// 代理管理
		{"GET", "/proxies", GetProxyList},
		{"GET", "/proxies/container-targets", GetFRPTargets},
		{"POST", "/proxies/confirm-binding", ConfirmProxyBinding},
		{"POST", "/proxies", AddProxy},
		{"PUT", "/proxies", UpdateProxy},
		{"DELETE", "/proxies", DeleteProxy},

		// 基础配置更新
		{"PUT", "/config/base", UpdateBaseConfig},

		// LXC容器管理
		{"GET", "/lxc/list", GetLxcList},
		{"GET", "/lxc/storage", GetLxcStorage},
		{"POST", "/lxc/storage/pools", CreateLxcStoragePool},
		{"GET", "/lxc/storage/mounts/:name", GetLxcStorageMounts},
		{"GET", "/lxc/storage/mounts/:name/templates", GetLxcMountTemplates},
		{"POST", "/lxc/storage/mounts/:name", SaveLxcStorageMount},
		{"PUT", "/lxc/storage/mounts/:name/:device", SaveLxcStorageMount},
		{"DELETE", "/lxc/storage/mounts/:name/:device", DeleteLxcStorageMount},
		{"GET", "/lxc/storage/moves", GetLxcStorageMoves},
		{"POST", "/lxc/storage/moves", StartLxcStorageMove},
		{"GET", "/lxc/groups", GetLxcGroups},
		{"POST", "/lxc/groups", CreateLxcGroup},
		{"PUT", "/lxc/groups/container", UpdateLxcContainerGroups},
		{"POST", "/lxc/create", CreateLxcContainer},
		{"DELETE", "/lxc/delete", DeleteLxcContainer},
		{"POST", "/lxc/restart", RestartLxcContainer},
		{"POST", "/lxc/start", StartLxcContainer},
		{"POST", "/lxc/stop", StopLxcContainer},
		{"POST", "/lxc/force-stop", ForceStopLxcContainer},
		{"POST", "/lxc/backup", BackupLxcContainer},
		{"GET", "/lxc/backup-status", GetLxcBackupStatus},
		{"GET", "/lxc/restore-status", GetLxcRestoreStatus},
		{"GET", "/lxc/backup-archives", GetLxcBackupArchives},
		{"DELETE", "/lxc/backup-archives", DeleteLxcBackupArchive},
		{"GET", "/lxc/metrics", GetLxcMetrics},
		{"GET", "/lxc/config/:name", GetLxcContainerConfig},
		{"PUT", "/lxc/config", UpdateLxcContainerConfig},
		{"PUT", "/lxc/password", ChangePasswordLxcContainer},

		// Docker管理
		{"GET", "/docker/list", GetDockerList},
		{"POST", "/docker/start", StartDockerContainer},
		{"POST", "/docker/stop", StopDockerContainer},
		{"POST", "/docker/restart", RestartDockerContainer},
		{"DELETE", "/docker/delete", DeleteDockerContainer},
		{"DELETE", "/docker/images", DeleteDockerImage},

		// 文档管理
		{"GET", "/documents", GetDocumentList},
		{"GET", "/documents/:id", GetDocument},
		{"POST", "/documents", CreateDocument},
		{"PUT", "/documents", UpdateDocument},
		{"DELETE", "/documents", DeleteDocument},

		// 图片上传
		{"POST", "/upload/image", UploadImage},
	}
	for _, route := range routes {
		handler := route.handler
		if forward != nil {
			handler = forward
		}
		group.Handle(route.method, route.path, handler)
	}
}

func UpdateRoutes(group *gin.RouterGroup) {
	group.POST("/system-update/check", CheckSystemUpdate)
	group.POST("/system-update/probe", ProbeSystemUpdate)
	group.POST("/system-update/apply", ApplySystemUpdate)
}
