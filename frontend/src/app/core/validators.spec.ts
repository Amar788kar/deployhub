import { isValidBranch, isValidName, isValidRepoUrl } from './validators';

// Cases taken from backend/internal/project/project_test.go behaviour.
describe('project validators', () => {
  it('accepts GitHub HTTPS repository URLs only', () => {
    for (const ok of [
      'https://github.com/Amar788kar/node-render-demo-',
      'https://github.com/owner/repo.git',
      'https://github.com/owner/repo/',
      'https://github.com/o/my.repo_name',
    ]) {
      expect(isValidRepoUrl(ok), ok).toBe(true);
    }
    for (const bad of [
      'http://github.com/owner/repo',
      'https://gitlab.com/owner/repo',
      'https://github.com/owner',
      'https://github.com/owner/repo/tree/main',
      'https://user:pass@github.com/owner/repo',
      'https://github.com/owner/repo?x=1',
      'https://github.com/owner/repo#readme',
      'https://github.com/-owner/repo',
      'https://github.com/owner/..',
      'git@github.com:owner/repo.git',
      'file:///etc/passwd',
      '',
    ]) {
      expect(isValidRepoUrl(bad), bad).toBe(false);
    }
  });

  it('validates branch names like the API', () => {
    for (const ok of ['main', 'release/1.2', 'feature/new-ui', 'v1.0.0', 'deployhub']) {
      expect(isValidBranch(ok), ok).toBe(true);
    }
    for (const bad of [
      '-x',
      '--upload-pack=x',
      '/main',
      'main/',
      'a..b',
      'a//b',
      'a/.b',
      '.hidden',
      'x.lock',
      'x.',
      '@',
      'a b',
      'a;rm',
      '$(x)',
      '',
    ]) {
      expect(isValidBranch(bad), bad).toBe(false);
    }
  });

  it('validates project names (case folded like the API)', () => {
    for (const ok of ['api', 'web-01', 'a', 'API']) expect(isValidName(ok), ok).toBe(true);
    for (const bad of ['-api', 'api-', 'a_b', 'a.b', '', 'x'.repeat(64)])
      expect(isValidName(bad), bad).toBe(false);
  });
});
