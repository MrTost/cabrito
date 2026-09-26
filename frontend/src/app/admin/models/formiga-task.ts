export type ExecutionStatus = 'unspecified' | 'running' | 'succeeded' | 'failed' | 'stopped';
export type TriggerSource = 'unspecified' | 'cron' | 'manual';

export interface FormigaExecution {
  executionId: string;
  taskId: string;
  status: ExecutionStatus;
  trigger: TriggerSource;
  startedAt: string;
  finishedAt?: string;
  error?: string;
}

export interface FormigaTask {
  taskId: string;
  name: string;
  description: string;
  cronExpr: string;
  enabled: boolean;
  lastExecution?: FormigaExecution;
}
