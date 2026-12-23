package service_test

import (
	"context"
	"testing"

	"zee-mirror/internal/domain"
	"zee-mirror/internal/repository/mocks"
	"zee-mirror/internal/service"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateTask_NameStaysInTaskFolder(t *testing.T) {
	tm, _ := newTestTaskManager(t)
	task, err := tm.CreateTask(service.NewTask{
		Type: service.TypeMirror, URL: "https://example.com/a", FileName: "../../config/rclone.conf",
		ChatID: 1, MessageID: 1, UserID: 123,
	})
	require.NoError(t, err)
	require.Equal(t, ".._.._config_rclone.conf", task.FileName)
	require.Equal(t, task.FileName, task.OrigFileName)

	sub, err := tm.CreatePlaylistSubTask(task, service.NewTask{Type: service.TypeYTDLP, URL: "https://example.com/b", FileName: "../x"}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, ".._x", sub.FileName)
}

func TestScheduler_DropsStoredLocalFileURL(t *testing.T) {
	tm, _ := newTestTaskManager(t)
	repo := new(mocks.MockRepository)
	repo.On("GetPendingScheduled", mock.Anything).Return([]domain.ScheduledTask{
		{ID: "s1", TaskType: "mirror", URL: "file:///app/config/rclone.conf"},
	}, nil)
	repo.On("DeleteScheduled", mock.Anything, "s1").Return(nil)

	service.NewScheduler(repo, tm).ProcessDueForTest(context.Background())

	repo.AssertCalled(t, "DeleteScheduled", mock.Anything, "s1")
	require.Empty(t, tm.Tasks)
}
