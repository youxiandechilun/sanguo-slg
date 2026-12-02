package liveops

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

func (s *TaskService) Status(ctx context.Context, role model.Role) (TasksStatus, error) {
	var status TasksStatus
	err := s.read(ctx, role, func(p taskProfile, d taskDaily, created, now time.Time) error {
		status = TasksStatus{BusinessDay: businessDate(now), DailyPoints: d.Points, OpeningDay: taskLocalDay(created, now),
			OpeningEnd: time.Unix(p.EndUnix, 0).UTC(), OpeningCompleted: p.OpeningCount,
			RedPoints:  s.rules.dots.view(p.Dots),
			DailyTasks: make([]TaskView, 0, len(s.rules.Daily)), DailyChests: make([]TaskView, 0, len(s.rules.Chests)),
			OpeningTasks: make([]TaskView, 0, len(s.rules.Opening)), OpeningMilestones: make([]TaskView, 0, len(s.rules.Milestones)),
			Achievements: make([]TaskView, 0, len(s.rules.Achievements))}
		for _, goal := range s.rules.Daily {
			view := taskGoalView(goal, d.Counts[goal.Metric], true, false)
			view.Complete = d.Done[goal.ID]
			status.DailyTasks = append(status.DailyTasks, view)
		}
		for _, chest := range s.rules.Chests {
			key := taskNumber(chest.Points)
			status.DailyChests = append(status.DailyChests, TaskView{ID: key, Progress: int64(d.Points), Target: int64(chest.Points),
				Complete: d.Points >= chest.Points, Open: true, Claimed: d.Claimed[key], Grants: chest.Grants})
		}
		for _, goal := range s.rules.Opening {
			status.OpeningTasks = append(status.OpeningTasks, taskGoalView(goal, p.Opening[goal.Metric],
				!p.Closed && status.OpeningDay >= goal.OpensDay, p.Claimed[goal.ID]))
		}
		for _, milestone := range s.rules.Milestones {
			status.OpeningMilestones = append(status.OpeningMilestones, TaskView{ID: taskNumber(milestone.Completed),
				Progress: int64(p.OpeningCount), Target: int64(milestone.Completed), Complete: p.OpeningCount >= milestone.Completed,
				Open: !p.Closed, Claimed: p.Claimed[openingPrizeKey(milestone.Completed)], Grants: milestone.Grants})
		}
		for _, goal := range s.rules.Achievements {
			status.Achievements = append(status.Achievements, taskGoalView(goal, p.Life[goal.Metric], true, p.Claimed[goal.ID]))
		}
		return nil
	})
	return status, err
}

func taskGoalView(row taskGoal, value int64, open, claimed bool) TaskView {
	name := row.Name
	if name == "" {
		name = row.Label
	}
	return TaskView{ID: row.ID, Name: name, Metric: row.Metric, Progress: value, Target: row.Target, Points: row.Points,
		OpensDay: row.OpensDay, Complete: value >= row.Target, Open: open, Claimed: claimed, Grants: row.Grants}
}

func (s *TaskService) RedPoints(ctx context.Context, role model.Role) (RedPointStatus, error) {
	var out RedPointStatus
	err := s.read(ctx, role, func(p taskProfile, _ taskDaily, _, _ time.Time) error {
		out = s.rules.dots.view(p.Dots)
		return nil
	})
	return out, err
}

type TaskHandler struct{ service *TaskService }

func NewTaskHandler(service *TaskService) *TaskHandler { return &TaskHandler{service: service} }

func (h *TaskHandler) Register(mux *http.ServeMux, auth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/liveops.tasks.status", auth(h.status))
	mux.HandleFunc("POST /api/game/v1/liveops.tasks.claim", auth(h.claim))
	mux.HandleFunc("POST /api/game/v1/liveops.redpoints.status", auth(h.points))
}

func taskRequestRole(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 48001, "请先登录游戏")
	}
	return role, ok
}

func (h *TaskHandler) status(w http.ResponseWriter, r *http.Request) {
	role, ok := taskRequestRole(w, r)
	if !ok {
		return
	}
	out, err := h.service.Status(r.Context(), role)
	sendTask(w, r, out, err)
}

func (h *TaskHandler) points(w http.ResponseWriter, r *http.Request) {
	role, ok := taskRequestRole(w, r)
	if !ok {
		return
	}
	out, err := h.service.RedPoints(r.Context(), role)
	sendTask(w, r, out, err)
}

func (h *TaskHandler) claim(w http.ResponseWriter, r *http.Request) {
	role, ok := taskRequestRole(w, r)
	if !ok {
		return
	}
	var claim TaskClaim
	if !gamehttp.Decode(w, r, &claim) {
		return
	}
	out, err := h.service.Claim(r.Context(), role, claim)
	sendTask(w, r, out, err)
}

func sendTask[T any](w http.ResponseWriter, r *http.Request, out T, err error) {
	switch {
	case err == nil:
		response.OK(w, out)
	case errors.Is(err, ErrTaskInvalid):
		response.Fail(w, http.StatusBadRequest, 48002, ErrTaskInvalid.Error())
	case errors.Is(err, ErrTaskLocked):
		response.Fail(w, http.StatusConflict, 48003, ErrTaskLocked.Error())
	case errors.Is(err, ErrTaskConflict):
		response.Fail(w, http.StatusConflict, 48004, ErrTaskConflict.Error())
	case errors.Is(err, ErrTaskNotFound):
		response.Fail(w, http.StatusNotFound, 48005, ErrTaskNotFound.Error())
	default:
		slog.ErrorContext(r.Context(), "liveops task operation failed", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 48999, "任务暂不可用")
	}
}
