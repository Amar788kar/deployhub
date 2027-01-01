import { ChangeDetectionStrategy, Component } from '@angular/core';
import { MatButton } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { StateView } from '../shared/state-view';

@Component({
  selector: 'dh-not-found',
  imports: [RouterLink, MatButton, StateView],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page">
      <dh-state
        kind="empty"
        icon="explore_off"
        title="Page introuvable"
        message="Cette adresse ne correspond à aucune page de DeployHub."
      >
        <a matButton="filled" routerLink="/">Retour aux projets</a>
      </dh-state>
    </div>
  `,
})
export class NotFoundPage {}
