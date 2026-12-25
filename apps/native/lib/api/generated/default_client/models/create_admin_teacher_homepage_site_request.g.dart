// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_admin_teacher_homepage_site_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateAdminTeacherHomepageSiteRequest
_$CreateAdminTeacherHomepageSiteRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'adapter_key',
      'base_url',
      'code',
      'enabled',
      'name',
      'reason',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
    ],
    requiredKeys: const ['base_url', 'code', 'name'],
    disallowNullValues: const [
      'adapter_key',
      'base_url',
      'code',
      'enabled',
      'name',
      'reason',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
    ],
  );
  return CreateAdminTeacherHomepageSiteRequest(
    adapterKey: json['adapter_key'] as String?,
    baseUrl: json['base_url'] as String,
    code: json['code'] as String,
    enabled: json['enabled'] as bool?,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    scheduleDays: CreateAdminTeacherHomepageSiteRequest._read_scheduleDays(
      json['schedule_days'],
    ),
    scheduleEnabled: json['schedule_enabled'] as bool?,
    scheduleStartMinute:
        CreateAdminTeacherHomepageSiteRequest._read_scheduleStartMinute(
          json['schedule_start_minute'],
        ),
    scheduleTimezone: json['schedule_timezone'] as String?,
    scheduleWindowMinutes:
        CreateAdminTeacherHomepageSiteRequest._read_scheduleWindowMinutes(
          json['schedule_window_minutes'],
        ),
  );
}

Map<String, dynamic> _$CreateAdminTeacherHomepageSiteRequestToJson(
  CreateAdminTeacherHomepageSiteRequest instance,
) => <String, dynamic>{
  'adapter_key': ?instance.adapterKey,
  'base_url': instance.baseUrl,
  'code': instance.code,
  'enabled': ?instance.enabled,
  'name': instance.name,
  'reason': ?instance.reason,
  'schedule_days': ?CreateAdminTeacherHomepageSiteRequest._write_scheduleDays(
    instance.scheduleDays,
  ),
  'schedule_enabled': ?instance.scheduleEnabled,
  'schedule_start_minute':
      ?CreateAdminTeacherHomepageSiteRequest._write_scheduleStartMinute(
        instance.scheduleStartMinute,
      ),
  'schedule_timezone': ?instance.scheduleTimezone,
  'schedule_window_minutes':
      ?CreateAdminTeacherHomepageSiteRequest._write_scheduleWindowMinutes(
        instance.scheduleWindowMinutes,
      ),
};
