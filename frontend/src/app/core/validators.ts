import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

// Same rules as backend/internal/project/project.go. The API stays the
// authority: these only give feedback before the request.

const nameRe = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;
const ownerRe = /^[A-Za-z0-9][A-Za-z0-9-]{0,38}$/;
const repoRe = /^[A-Za-z0-9._-]{1,100}$/;
const branchRe = /^[A-Za-z0-9._/-]{1,200}$/;

export function isValidName(v: string): boolean {
  return nameRe.test(v.trim().toLowerCase());
}

export function isValidRepoUrl(raw: string): boolean {
  let u: URL;
  try {
    u = new URL(raw.trim());
  } catch {
    return false;
  }
  if (
    u.protocol !== 'https:' ||
    u.host !== 'github.com' ||
    u.username ||
    u.password ||
    u.search ||
    u.hash
  ) {
    return false;
  }
  const path = u.pathname.replace(/\/$/, '').replace(/\.git$/, '');
  const parts = path.split('/');
  return (
    parts.length === 3 &&
    parts[0] === '' &&
    ownerRe.test(parts[1]) &&
    repoRe.test(parts[2]) &&
    parts[2] !== '.' &&
    parts[2] !== '..'
  );
}

export function isValidBranch(b: string): boolean {
  return (
    branchRe.test(b) &&
    !b.startsWith('-') &&
    !b.startsWith('/') &&
    !b.startsWith('.') &&
    !b.endsWith('/') &&
    !b.endsWith('.') &&
    !b.endsWith('.lock') &&
    !b.includes('..') &&
    !b.includes('//') &&
    !b.includes('/.') &&
    b !== '@'
  );
}

function rule(key: string, ok: (v: string) => boolean): ValidatorFn {
  return (c: AbstractControl<string>): ValidationErrors | null => {
    const v = (c.value ?? '').trim();
    return v === '' || ok(v) ? null : { [key]: true };
  };
}

export const projectName = rule('projectName', isValidName);
export const githubRepo = rule('githubRepo', isValidRepoUrl);
export const gitBranch = rule('gitBranch', isValidBranch);
