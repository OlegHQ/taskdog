package types

import (
	"github.com/nexo-tech/taskdog/internal/models"
)

type BoardSummary struct {
	TasksByStatus map[string]int64            `json:"TasksByStatus"`
	TotalTasks    int64                       `json:"TotalTasks"`
	Groups        []*models.GroupWithProgress `json:"Groups"`
	Categories    []*models.Category          `json:"Categories"`
	DayDate       string                      `json:"DayDate"`
}

type ReplanResult struct {
	ArchivedTasks    int64  `json:"ArchivedTasks"`
	CarriedOverTasks int64  `json:"CarriedOverTasks"`
	SnapshotCreated  bool   `json:"SnapshotCreated"`
	NewDayDate       string `json:"NewDayDate"`
}
