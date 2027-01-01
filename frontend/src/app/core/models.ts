// Shapes returned by the DeployHub API (backend/internal/*). Keep in sync with the Go structs.

export type DeploymentStatus = 'queued' | 'building' | 'running' | 'failed' | 'stopped';

export const ACTIVE_STATUSES: readonly DeploymentStatus[] = ['queued', 'building'];

export interface Project {
  id: number;
  name: string;
  repo_url: string;
  branch: string;
  container_port: number;
  created_at: string;
  updated_at: string;
}

export interface ProjectInput {
  name: string;
  repo_url: string;
  branch: string;
  container_port: number;
}

export interface Deployment {
  id: number;
  project_id: number;
  commit_sha: string | null;
  image_tag: string | null;
  status: DeploymentStatus;
  rollback_of: number | null;
  container_name: string | null;
  host_port: number | null;
  url: string | null;
  error: string | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

export interface DeploymentLog {
  id: number;
  deployment_id: number;
  stream: 'system' | 'build' | string;
  line: string;
  created_at: string;
}

export interface LogEvent {
  type: 'log' | 'status';
  log?: DeploymentLog;
  status?: DeploymentStatus;
  deployment?: Deployment;
  final?: boolean;
}

export interface Token {
  access_token: string;
  token_type: 'Bearer';
  expires_at: string;
}

export interface ApiErrorBody {
  error: { code: string; message: string; fields?: Record<string, string> };
}

/** A project with what the dashboard shows about it. */
export interface ProjectOverview {
  project: Project;
  latest: Deployment | null;
  live: Deployment | null;
}
