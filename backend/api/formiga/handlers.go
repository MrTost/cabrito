package formiga

import (
	pb "cabrito/formiga/rpc"
	"encoding/json"
	"net/http"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (api *Api) ListTasks(w http.ResponseWriter, r *http.Request) {
	response, err := api.client.ListTasks(r.Context(), &pb.ListTasksRequest{})
	if writeGrpcError(w, err) {
		return
	}

	tasks := make([]TaskDto, 0, len(response.GetTasks()))
	for _, task := range response.GetTasks() {
		tasks = append(tasks, taskToDto(task))
	}

	writeJson(w, http.StatusOK, tasks)
}

type updateScheduleBody struct {
	CronExpr string `json:"cronExpr"`
	Enabled  bool   `json:"enabled"`
}

func (api *Api) UpdateSchedule(w http.ResponseWriter, r *http.Request) {
	var body updateScheduleBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	task, err := api.client.UpdateSchedule(r.Context(), &pb.UpdateScheduleRequest{
		TaskId:   r.PathValue("taskId"),
		CronExpr: body.CronExpr,
		Enabled:  body.Enabled,
	})
	if writeGrpcError(w, err) {
		return
	}

	writeJson(w, http.StatusOK, taskToDto(task))
}

func (api *Api) TriggerTask(w http.ResponseWriter, r *http.Request) {
	execution, err := api.client.TriggerTask(r.Context(), &pb.TriggerTaskRequest{
		TaskId: r.PathValue("taskId"),
	})
	if writeGrpcError(w, err) {
		return
	}

	writeJson(w, http.StatusAccepted, executionToDto(execution))
}

func (api *Api) StopTask(w http.ResponseWriter, r *http.Request) {
	response, err := api.client.StopTask(r.Context(), &pb.StopTaskRequest{
		TaskId: r.PathValue("taskId"),
	})
	if writeGrpcError(w, err) {
		return
	}

	writeJson(w, http.StatusOK, map[string]bool{"stopped": response.GetStopped()})
}

func (api *Api) ListExecutions(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}

	response, err := api.client.ListExecutions(r.Context(), &pb.ListExecutionsRequest{
		TaskId: r.PathValue("taskId"),
		Limit:  int32(limit),
	})
	if writeGrpcError(w, err) {
		return
	}

	executions := make([]ExecutionDto, 0, len(response.GetExecutions()))
	for _, execution := range response.GetExecutions() {
		executions = append(executions, executionToDto(execution))
	}

	writeJson(w, http.StatusOK, executions)
}

func writeJson(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(body)
}

// writeGrpcError translates a gRPC error into an HTTP response and reports
// whether it wrote one (so the caller can bail out).
func writeGrpcError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}

	st, ok := status.FromError(err)
	if !ok {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return true
	}

	switch st.Code() {
	case codes.NotFound:
		http.Error(w, st.Message(), http.StatusNotFound)
	case codes.InvalidArgument:
		http.Error(w, st.Message(), http.StatusBadRequest)
	case codes.FailedPrecondition:
		http.Error(w, st.Message(), http.StatusConflict)
	case codes.Unavailable:
		http.Error(w, "formiga is unavailable", http.StatusServiceUnavailable)
	default:
		http.Error(w, st.Message(), http.StatusInternalServerError)
	}

	return true
}
