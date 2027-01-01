import { Routes } from '@angular/router';
import { authGuard, guestGuard } from './core/auth';
import { Shell } from './shell';

export const routes: Routes = [
  {
    path: 'login',
    canActivate: [guestGuard],
    title: 'Connexion · DeployHub',
    loadComponent: () => import('./pages/login').then((m) => m.LoginPage),
  },
  {
    path: '',
    component: Shell,
    canActivate: [authGuard],
    children: [
      {
        path: '',
        title: 'Projets · DeployHub',
        loadComponent: () => import('./pages/dashboard').then((m) => m.DashboardPage),
      },
      {
        path: 'projects/new',
        title: 'Nouveau projet · DeployHub',
        loadComponent: () => import('./pages/project-form').then((m) => m.ProjectFormPage),
      },
      {
        path: 'projects/:id',
        title: 'Projet · DeployHub',
        loadComponent: () => import('./pages/project-detail').then((m) => m.ProjectDetailPage),
      },
      {
        path: 'projects/:id/edit',
        title: 'Modifier le projet · DeployHub',
        loadComponent: () => import('./pages/project-form').then((m) => m.ProjectFormPage),
      },
      {
        path: 'deployments/:id',
        title: 'Déploiement · DeployHub',
        loadComponent: () => import('./pages/deployment').then((m) => m.DeploymentPage),
      },
      {
        path: '**',
        title: 'Page introuvable · DeployHub',
        loadComponent: () => import('./pages/not-found').then((m) => m.NotFoundPage),
      },
    ],
  },
];
