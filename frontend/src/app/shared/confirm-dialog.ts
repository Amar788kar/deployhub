import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { MatButton } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialog, MatDialogModule } from '@angular/material/dialog';
import { Observable } from 'rxjs';

export interface ConfirmData {
  title: string;
  body: string;
  /** Monospace detail, e.g. the image tag that will run. */
  detail?: string;
  confirm: string;
  danger?: boolean;
}

/** Focus-locked confirmation for actions that change what is running. */
@Component({
  selector: 'dh-confirm',
  imports: [MatDialogModule, MatButton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h2 mat-dialog-title>{{ data.title }}</h2>
    <mat-dialog-content>
      <p>{{ data.body }}</p>
      @if (data.detail) {
        <code class="mono">{{ data.detail }}</code>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button matButton type="button" [mat-dialog-close]="false">Annuler</button>
      <button
        matButton="filled"
        type="button"
        class="press"
        [class.danger]="data.danger"
        [mat-dialog-close]="true"
        cdkFocusInitial
      >
        {{ data.confirm }}
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    p {
      margin: 0 0 var(--s-3);
      color: var(--text-2);
      max-width: 46ch;
    }
    code {
      display: block;
      padding: var(--s-2) var(--s-3);
      border-radius: var(--r-sm);
      background: var(--surface-2);
      color: var(--text);
      overflow-wrap: anywhere;
    }
    .danger {
      --mat-button-filled-container-color: var(--st-failed);
      --mat-button-filled-label-text-color: oklch(0.99 0 0);
    }
  `,
})
export class ConfirmDialog {
  protected readonly data = inject<ConfirmData>(MAT_DIALOG_DATA);
}

export function confirm(dialog: MatDialog, data: ConfirmData): Observable<boolean | undefined> {
  return dialog
    .open<ConfirmDialog, ConfirmData, boolean>(ConfirmDialog, {
      data,
      width: '440px',
      autoFocus: 'dialog',
    })
    .afterClosed();
}
