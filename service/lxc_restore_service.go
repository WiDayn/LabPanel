package service

import (
	"LabPanel/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type LxcRestoreManager struct {
	mu       sync.RWMutex
	restores map[string]*models.LxcRestoreStatus
}

var defaultLxcRestoreManager = NewLxcRestoreManager()

func NewLxcRestoreManager() *LxcRestoreManager {
	return &LxcRestoreManager{
		restores: make(map[string]*models.LxcRestoreStatus),
	}
}

func GetLxcRestoreManager() *LxcRestoreManager {
	return defaultLxcRestoreManager
}

func (m *LxcRestoreManager) StartProvision(req models.CreateLxcRequest) (*models.LxcRestoreStatus, error) {
	return m.startProvision(req, func(req models.CreateLxcRequest) ([]string, error) {
		return NewLxcService().createContainerLocked(req)
	})
}

func (m *LxcRestoreManager) startProvision(req models.CreateLxcRequest, run func(models.CreateLxcRequest) ([]string, error)) (*models.LxcRestoreStatus, error) {
	req, err := normalizeLxcCreateRequest(req)
	if err != nil {
		return nil, err
	}
	name := req.Name

	m.mu.Lock()
	if existing, ok := m.restores[name]; ok && (existing.Status == models.LxcBackupStatusQueued || existing.Status == models.LxcBackupStatusRunning) {
		statusCopy := *existing
		m.mu.Unlock()
		return &statusCopy, nil
	}
	release, err := lockLxcOperation(name)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}

	now := time.Now()
	status := &models.LxcRestoreStatus{
		Name:       name,
		TaskID:     fmt.Sprintf("%s-provision-%d", sanitizeBackupName(name), now.UnixNano()),
		Status:     models.LxcBackupStatusQueued,
		Stage:      "queued",
		Progress:   5,
		Message:    "容器任务已提交",
		BackupFile: req.BackupFile,
		StartedAt:  now,
		UpdatedAt:  now,
	}
	m.restores[name] = status
	statusCopy := *status
	m.mu.Unlock()

	go m.runProvision(req, statusCopy.TaskID, release, run)

	return &statusCopy, nil
}

func (m *LxcRestoreManager) runProvision(req models.CreateLxcRequest, taskID string, release func(), run func(models.CreateLxcRequest) ([]string, error)) {
	name := req.Name
	restored := req.SourceType == models.LxcCreateSourceBackup

	m.updateStatus(name, taskID, func(status *models.LxcRestoreStatus) {
		status.Status = models.LxcBackupStatusRunning
		status.Stage = "creating"
		status.Progress = 20
		status.Message = "正在准备镜像或初始化容器"
		if restored {
			status.Stage = "importing"
			status.Message = "正在后台导入备份包并初始化容器"
		}
	})

	warnings, err := func() ([]string, error) {
		defer release()
		return run(req)
	}()
	if err != nil {
		m.updateStatus(name, taskID, func(status *models.LxcRestoreStatus) {
			status.Status = models.LxcBackupStatusFailed
			status.Stage = "failed"
			status.Progress = 100
			status.Message = err.Error()
			var partial *LxcProvisionError
			if errors.As(err, &partial) {
				status.ContainerCreated = true
				status.FailureStage = partial.Stage
			}
			now := time.Now()
			status.FinishedAt = &now
		})
		return
	}

	m.updateStatus(name, taskID, func(status *models.LxcRestoreStatus) {
		status.Status = models.LxcBackupStatusCompleted
		status.Stage = "completed"
		status.Progress = 100
		status.Message = "容器创建完成"
		if restored {
			status.Message = "容器已从备份恢复完成"
		}
		status.ContainerCreated = true
		status.Warnings = warnings
		if len(warnings) > 0 {
			status.Message += "；" + strings.Join(warnings, "；")
		}
		now := time.Now()
		status.FinishedAt = &now
	})
}

func (m *LxcRestoreManager) updateStatus(name, taskID string, update func(status *models.LxcRestoreStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()

	status, ok := m.restores[name]
	if !ok || status.TaskID != taskID {
		return
	}

	update(status)
	status.UpdatedAt = time.Now()
}

func (m *LxcRestoreManager) ListRestores() []models.LxcRestoreStatus {
	m.mu.RLock()
	restores := make([]models.LxcRestoreStatus, 0, len(m.restores))
	activeNames := make(map[string]struct{}, len(m.restores))
	for _, status := range m.restores {
		restores = append(restores, *status)
		if status.Status == models.LxcBackupStatusQueued || status.Status == models.LxcBackupStatusRunning {
			activeNames[status.Name] = struct{}{}
		}
	}
	m.mu.RUnlock()
	for _, status := range restores {
		if status.Status == models.LxcBackupStatusRunning && status.Stage == "creating" {
			if output, err := lxcStorageCommand(2*time.Second, "query", "/1.0/operations?recursion=1"); err == nil {
				applyLxcImageDownloadProgress(restores, output)
			}
			break
		}
	}

	for _, external := range activeImportProcessStatuses() {
		if _, exists := activeNames[external.Name]; exists {
			continue
		}
		restores = append(restores, external)
	}

	sort.Slice(restores, func(i, j int) bool {
		return restores[i].UpdatedAt.After(restores[j].UpdatedAt)
	})

	return restores
}

var lxcDownloadPercent = regexp.MustCompile(`\b([0-9]{1,3})%`)

func applyLxcImageDownloadProgress(tasks []models.LxcRestoreStatus, output []byte) {
	var operations map[string][]struct {
		Resources map[string][]string `json:"resources"`
		Metadata  struct {
			DownloadProgress string `json:"download_progress"`
		} `json:"metadata"`
	}
	if json.Unmarshal(output, &operations) != nil {
		return
	}
	byInstance := make(map[string]string)
	for _, operation := range operations["running"] {
		instances := operation.Resources["instances"]
		if len(instances) == 1 && operation.Metadata.DownloadProgress != "" {
			if target, err := url.Parse(instances[0]); err == nil {
				byInstance[target.Path] = operation.Metadata.DownloadProgress
			}
		}
	}
	for i := range tasks {
		task := &tasks[i]
		if task.Status != models.LxcBackupStatusRunning || task.Stage != "creating" {
			continue
		}
		task.ImageDownload = byInstance["/1.0/instances/"+task.Name]
		if match := lxcDownloadPercent.FindStringSubmatch(task.ImageDownload); len(match) == 2 {
			if percent, err := strconv.Atoi(match[1]); err == nil && percent <= 100 {
				task.ImageDownloadPct = &percent
			}
		}
	}
}
