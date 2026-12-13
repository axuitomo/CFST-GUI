package appcore

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/fileio"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/jsoncompat"
)

func (s *Service) LoadSchedulerStatus() (SchedulerStatus, bool, error) {
	s.schedulerStatusMu.Lock()
	defer s.schedulerStatusMu.Unlock()
	return s.loadSchedulerStatusUnlocked()
}

func (s *Service) SaveSchedulerStatus(status SchedulerStatus) error {
	s.schedulerStatusMu.Lock()
	defer s.schedulerStatusMu.Unlock()
	return s.saveSchedulerStatusUnlocked(status)
}

func (s *Service) UpdateSchedulerStatus(mutate func(*SchedulerStatus) error) (SchedulerStatus, error) {
	if mutate == nil {
		status, _, err := s.LoadSchedulerStatus()
		return status, err
	}
	s.schedulerStatusMu.Lock()
	defer s.schedulerStatusMu.Unlock()
	status, existed, err := s.loadSchedulerStatusUnlocked()
	if err != nil {
		return status, err
	}
	if !existed {
		status.ConfigSource = s.schedulerDefaults().ConfigSource
		status.LastMessage = i18n.Text("定时任务未启用。", "Scheduled task is disabled.")
	}
	if err := mutate(&status); err != nil {
		return status, err
	}
	if err := s.saveSchedulerStatusUnlocked(status); err != nil {
		return status, err
	}
	return status, nil
}

func (s *Service) loadSchedulerStatusUnlocked() (SchedulerStatus, bool, error) {
	path := s.StorageLayout().SchedulerPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SchedulerStatus{}, false, nil
		}
		return SchedulerStatus{}, false, err
	}
	var status SchedulerStatus
	if _, err := jsoncompat.UnmarshalJSONCompat(raw, &status); err != nil {
		return SchedulerStatus{}, true, err
	}
	return status, true, nil
}

func (s *Service) saveSchedulerStatusUnlocked(status SchedulerStatus) error {
	raw, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteFileAtomic(s.StorageLayout().SchedulerPath(), raw, 0o600)
}
