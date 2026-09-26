package formiga

import (
	"cabrito/logstream"
	pb "cabrito/rpc/formiga"
	"context"
)

type grpcServer struct {
	pb.UnimplementedFormigaServer
	manager *Manager
}

func newGrpcServer(manager *Manager) *grpcServer {
	return &grpcServer{manager: manager}
}

func (s *grpcServer) ListTasks(ctx context.Context, req *pb.ListTasksRequest) (*pb.ListTasksResponse, error) {
	return s.manager.ListTasks()
}

func (s *grpcServer) UpdateSchedule(ctx context.Context, req *pb.UpdateScheduleRequest) (*pb.Task, error) {
	return s.manager.UpdateSchedule(req.GetTaskId(), req.GetCronExpr(), req.GetEnabled())
}

func (s *grpcServer) TriggerTask(ctx context.Context, req *pb.TriggerTaskRequest) (*pb.Execution, error) {
	return s.manager.TriggerTask(req.GetTaskId(), pb.TriggerSource_TRIGGER_SOURCE_MANUAL)
}

func (s *grpcServer) StopTask(ctx context.Context, req *pb.StopTaskRequest) (*pb.StopTaskResponse, error) {
	return s.manager.StopTask(req.GetTaskId())
}

func (s *grpcServer) ListExecutions(ctx context.Context, req *pb.ListExecutionsRequest) (*pb.ListExecutionsResponse, error) {
	return s.manager.ListExecutions(req.GetTaskId(), req.GetLimit())
}

func (s *grpcServer) StreamLogs(req *pb.StreamLogsRequest, stream pb.Formiga_StreamLogsServer) error {
	history, lines, cancel := logstream.Default.Subscribe()
	defer cancel()

	for _, line := range history {
		if err := stream.Send(&pb.LogLine{Text: line}); err != nil {
			return err
		}
	}

	ctx := stream.Context()
	for {
		select {
		case <-ctx.Done():
			return nil
		case line := <-lines:
			if err := stream.Send(&pb.LogLine{Text: line}); err != nil {
				return err
			}
		}
	}
}

func (s *grpcServer) StreamExecutionLog(req *pb.StreamExecutionLogRequest, stream pb.Formiga_StreamExecutionLogServer) error {
	history, lines, done, cancel, err := s.manager.StreamExecutionLog(req.GetExecutionId())
	if err != nil {
		return err
	}
	if cancel != nil {
		defer cancel()
	}

	for _, line := range history {
		if err := stream.Send(&pb.LogLine{Text: line}); err != nil {
			return err
		}
	}

	if lines == nil {
		return nil
	}

	ctx := stream.Context()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-done:
			// Drain whatever's left in the buffer, then close: the
			// execution finished and no more lines are coming.
			for {
				select {
				case line := <-lines:
					if err := stream.Send(&pb.LogLine{Text: line}); err != nil {
						return err
					}
				default:
					return nil
				}
			}
		case line := <-lines:
			if err := stream.Send(&pb.LogLine{Text: line}); err != nil {
				return err
			}
		}
	}
}
