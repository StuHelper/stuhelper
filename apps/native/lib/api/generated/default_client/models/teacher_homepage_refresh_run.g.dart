// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_refresh_run.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageRefreshRun _$TeacherHomepageRefreshRunFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'deadline_at',
      'diagnostic',
      'duration_ms',
      'failure_reason',
      'finished_at',
      'id',
      'matched_count',
      'mode',
      'requested_at',
      'requested_by',
      'requests_count',
      'river_job_id',
      'school_id',
      'site_id',
      'sites_fetched',
      'started_at',
      'status',
      'trigger',
      'unmatched_count',
    ],
    requiredKeys: const [
      'deadline_at',
      'duration_ms',
      'id',
      'matched_count',
      'mode',
      'requested_at',
      'requests_count',
      'school_id',
      'sites_fetched',
      'status',
      'trigger',
      'unmatched_count',
    ],
    disallowNullValues: const [
      'deadline_at',
      'diagnostic',
      'duration_ms',
      'failure_reason',
      'finished_at',
      'id',
      'matched_count',
      'mode',
      'requested_at',
      'requested_by',
      'requests_count',
      'river_job_id',
      'school_id',
      'site_id',
      'sites_fetched',
      'started_at',
      'status',
      'trigger',
      'unmatched_count',
    ],
  );
  return TeacherHomepageRefreshRun(
    deadlineAt: TeacherHomepageRefreshRun._read_deadlineAt(json['deadline_at']),
    diagnostic: json['diagnostic'] as Map<String, dynamic>?,
    durationMs: TeacherHomepageRefreshRun._read_durationMs(json['duration_ms']),
    failureReason: json['failure_reason'] as String?,
    finishedAt: TeacherHomepageRefreshRun._read_finishedAt(json['finished_at']),
    id: json['id'] as String,
    matchedCount: TeacherHomepageRefreshRun._read_matchedCount(
      json['matched_count'],
    ),
    mode: TeacherHomepageRefreshRun._read_mode(json['mode']),
    requestedAt: TeacherHomepageRefreshRun._read_requestedAt(
      json['requested_at'],
    ),
    requestedBy: json['requested_by'] as String?,
    requestsCount: TeacherHomepageRefreshRun._read_requestsCount(
      json['requests_count'],
    ),
    riverJobId: TeacherHomepageRefreshRun._read_riverJobId(
      json['river_job_id'],
    ),
    schoolId: json['school_id'] as String,
    siteId: json['site_id'] as String?,
    sitesFetched: TeacherHomepageRefreshRun._read_sitesFetched(
      json['sites_fetched'],
    ),
    startedAt: TeacherHomepageRefreshRun._read_startedAt(json['started_at']),
    status: TeacherHomepageRefreshRun._read_status(json['status']),
    trigger: TeacherHomepageRefreshRun._read_trigger(json['trigger']),
    unmatchedCount: TeacherHomepageRefreshRun._read_unmatchedCount(
      json['unmatched_count'],
    ),
  );
}

Map<String, dynamic> _$TeacherHomepageRefreshRunToJson(
  TeacherHomepageRefreshRun instance,
) => <String, dynamic>{
  'deadline_at': ?TeacherHomepageRefreshRun._write_deadlineAt(
    instance.deadlineAt,
  ),
  'diagnostic': ?instance.diagnostic,
  'duration_ms': ?TeacherHomepageRefreshRun._write_durationMs(
    instance.durationMs,
  ),
  'failure_reason': ?instance.failureReason,
  'finished_at': ?TeacherHomepageRefreshRun._write_finishedAt(
    instance.finishedAt,
  ),
  'id': instance.id,
  'matched_count': ?TeacherHomepageRefreshRun._write_matchedCount(
    instance.matchedCount,
  ),
  'mode': ?TeacherHomepageRefreshRun._write_mode(instance.mode),
  'requested_at': ?TeacherHomepageRefreshRun._write_requestedAt(
    instance.requestedAt,
  ),
  'requested_by': ?instance.requestedBy,
  'requests_count': ?TeacherHomepageRefreshRun._write_requestsCount(
    instance.requestsCount,
  ),
  'river_job_id': ?TeacherHomepageRefreshRun._write_riverJobId(
    instance.riverJobId,
  ),
  'school_id': instance.schoolId,
  'site_id': ?instance.siteId,
  'sites_fetched': ?TeacherHomepageRefreshRun._write_sitesFetched(
    instance.sitesFetched,
  ),
  'started_at': ?TeacherHomepageRefreshRun._write_startedAt(instance.startedAt),
  'status': ?TeacherHomepageRefreshRun._write_status(instance.status),
  'trigger': ?TeacherHomepageRefreshRun._write_trigger(instance.trigger),
  'unmatched_count': ?TeacherHomepageRefreshRun._write_unmatchedCount(
    instance.unmatchedCount,
  ),
};
