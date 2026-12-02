import { execFileSync } from 'node:child_process';

let repositoryVariables;

// Explicitly addressed worktrees must use their own index, config and objects.
export function gitEnvironment() {
  repositoryVariables ??= execFileSync('git', ['rev-parse', '--local-env-vars'], { encoding: 'utf8' }).trim().split('\n');
  const env = { ...process.env };
  for (const name of repositoryVariables) delete env[name];
  return env;
}
