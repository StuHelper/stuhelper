// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_admin_teacher_homepage_site_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateAdminTeacherHomepageSiteRequest
_$UpdateAdminTeacherHomepageSiteRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'adapter_key',
      'base_url',
      'enabled',
      'expected_revision',
      'name',
      'reason',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'adapter_key',
      'base_url',
      'enabled',
      'expected_revision',
      'name',
      'reason',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
    ],
  );
  return UpdateAdminTeacherHomepageSiteRequest(
    adapterKey: json['adapter_key'] as String?,
    baseUrl: json['base_url'] as String?,
    enabled: json['enabled'] as bool?,
    expectedRevision:
        UpdateAdminTeacherHomepageSiteRequest._read_expectedRevision(
          json['expected_revision'],
        ),
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    scheduleDays: UpdateAdminTeacherHomepageSiteRequest._read_scheduleDays(
      json['schedule_days'],
    ),
    scheduleEnabled: json['schedule_enabled'] as bool?,
    scheduleStartMinute:
        UpdateAdminTeacherHomepageSiteRequest._read_scheduleStartMinute(
          json['schedule_start_minute'],
        ),
    scheduleTimezone: json['schedule_timezone'] as String?,
    scheduleWindowMinutes:
        UpdateAdminTeacherHomepageSiteRequest._read_scheduleWindowMinutes(
          json['schedule_window_minutes'],
        ),
  );
}

Map<String, dynamic> _$UpdateAdminTeacherHomepageSiteRequestToJson(
  UpdateAdminTeacherHomepageSiteRequest instance,
) => <String, dynamic>{
  'adapter_key': ?instance.adapterKey,
  'base_url': ?instance.baseUrl,
  'enabled': ?instance.enabled,
  'expected_revision':
      ?UpdateAdminTeacherHomepageSiteRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'name': ?instance.name,
  'reason': ?instance.reason,
  'schedule_days': ?UpdateAdminTeacherHomepageSiteRequest._write_scheduleDays(
    instance.scheduleDays,
  ),
  'schedule_enabled': ?instance.scheduleEnabled,
  'schedule_start_minute':
      ?UpdateAdminTeacherHomepageSiteRequest._write_scheduleStartMinute(
        instance.scheduleStartMinute,
      ),
  'schedule_timezone': ?instance.scheduleTimezone,
  'schedule_window_minutes':
      ?UpdateAdminTeacherHomepageSiteRequest._write_scheduleWindowMinutes(
        instance.scheduleWindowMinutes,
      ),
};
