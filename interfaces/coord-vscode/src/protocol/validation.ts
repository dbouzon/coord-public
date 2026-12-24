import type { OpenMissionRequest } from './types';

export function isNonEmptyString(value: unknown): value is string {
  return typeof value === 'string' && value.trim().length > 0;
}

export function validateOpenMissionRequest(value: unknown): OpenMissionRequest {
  if (typeof value !== 'object' || value === null) {
    throw new Error('open mission request must be an object');
  }
  const req = value as Record<string, unknown>;
  if (!isNonEmptyString(req.title)) {
    throw new Error('title is required');
  }
  if (!isNonEmptyString(req.objective)) {
    throw new Error('objective is required');
  }
  if (!isNonEmptyString(req.project)) {
    throw new Error('project is required');
  }
  if (!isNonEmptyString(req.version)) {
    throw new Error('version is required');
  }
  if (!Array.isArray(req.participants) || req.participants.some((p) => !isNonEmptyString(p))) {
    throw new Error('participants must be a list of non-empty strings');
  }
  return {
    title: req.title,
    objective: req.objective,
    project: req.project,
    version: req.version,
    participants: req.participants as string[]
  };
}
