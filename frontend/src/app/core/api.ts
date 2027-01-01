import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { forkJoin, map, Observable, of, switchMap } from 'rxjs';
import { API_BASE } from './config';
import { Deployment, DeploymentLog, Project, ProjectInput, ProjectOverview } from './models';

/** Typed client for the DeployHub REST API. */
@Injectable({ providedIn: 'root' })
export class Api {
  private readonly http = inject(HttpClient);

  listProjects(): Observable<Project[]> {
    return this.http.get<Project[]>(`${API_BASE}/projects`);
  }

  getProject(id: number): Observable<Project> {
    return this.http.get<Project>(`${API_BASE}/projects/${id}`);
  }

  createProject(input: ProjectInput): Observable<Project> {
    return this.http.post<Project>(`${API_BASE}/projects`, input);
  }

  updateProject(id: number, input: ProjectInput): Observable<Project> {
    return this.http.put<Project>(`${API_BASE}/projects/${id}`, input);
  }

  deleteProject(id: number): Observable<void> {
    return this.http.delete<void>(`${API_BASE}/projects/${id}`);
  }

  listDeployments(projectId: number, limit = 50): Observable<Deployment[]> {
    const params = new HttpParams().set('limit', limit);
    return this.http.get<Deployment[]>(`${API_BASE}/projects/${projectId}/deployments`, { params });
  }

  getDeployment(id: number): Observable<Deployment> {
    return this.http.get<Deployment>(`${API_BASE}/deployments/${id}`);
  }

  deploy(projectId: number): Observable<Deployment> {
    return this.http.post<Deployment>(`${API_BASE}/projects/${projectId}/deployments`, null);
  }

  rollback(deploymentId: number): Observable<Deployment> {
    return this.http.post<Deployment>(`${API_BASE}/deployments/${deploymentId}/rollback`, null);
  }

  logs(deploymentId: number, after = 0, limit = 1000): Observable<DeploymentLog[]> {
    const params = new HttpParams().set('after', after).set('limit', limit);
    return this.http.get<DeploymentLog[]>(`${API_BASE}/deployments/${deploymentId}/logs`, {
      params,
    });
  }

  /**
   * Projects with their latest and live deployment. The API has no aggregate
   * endpoint yet, so this makes one request per project (see README, "Limites").
   */
  overview(recent = 20): Observable<ProjectOverview[]> {
    return this.listProjects().pipe(
      switchMap((projects) =>
        projects.length
          ? forkJoin(
              projects.map((p) =>
                this.listDeployments(p.id, recent).pipe(map((ds) => summarize(p, ds))),
              ),
            )
          : of([]),
      ),
    );
  }
}

/** Latest deployment and the one currently serving traffic. */
export function summarize(project: Project, deployments: Deployment[]): ProjectOverview {
  return {
    project,
    latest: deployments[0] ?? null,
    live: deployments.find((d) => d.status === 'running') ?? null,
  };
}
