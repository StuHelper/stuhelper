// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_site.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageSite _$TeacherHomepageSiteFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'adapter_key',
      'base_url',
      'code',
      'created_at',
      'enabled',
      'id',
      'name',
      'revision',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
      'school_id',
      'updated_at',
    ],
    requiredKeys: const [
      'adapter_key',
      'base_url',
      'code',
      'created_at',
      'enabled',
      'id',
      'name',
      'revision',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
      'school_id',
      'updated_at',
    ],
    disallowNullValues: const [
      'adapter_key',
      'base_url',
      'code',
      'created_at',
      'enabled',
      'id',
      'name',
      'revision',
      'schedule_days',
      'schedule_enabled',
      'schedule_start_minute',
      'schedule_timezone',
      'schedule_window_minutes',
      'school_id',
      'updated_at',
    ],
  );
  return TeacherHomepageSite(
    adapterKey: json['adapter_key'] as String,
    baseUrl: json['base_url'] as String,
    code: json['code'] as String,
    createdAt: TeacherHomepageSite._read_createdAt(json['created_at']),
    enabled: json['enabled'] as bool,
    id: json['id'] as String,
    name: json['name'] as String,
    revision: TeacherHomepageSite._read_revision(json['revision']),
    scheduleDays: TeacherHomepageSite._read_scheduleDays(json['schedule_days']),
    scheduleEnabled: json['schedule_enabled'] as bool,
    scheduleStartMinute: TeacherHomepageSite._read_scheduleStartMinute(
      json['schedule_start_minute'],
    ),
    scheduleTimezone: json['schedule_timezone'] as String,
    scheduleWindowMinutes: TeacherHomepageSite._read_scheduleWindowMinutes(
      json['schedule_window_minutes'],
    ),
    schoolId: json['school_id'] as String,
    updatedAt: TeacherHomepageSite._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TeacherHomepageSiteToJson(
  TeacherHomepageSite instance,
) => <String, dynamic>{
  'adapter_key': instance.adapterKey,
  'base_url': instance.baseUrl,
  'code': instance.code,
  'created_at': ?TeacherHomepageSite._write_createdAt(instance.createdAt),
  'enabled': instance.enabled,
  'id': instance.id,
  'name': instance.name,
  'revision': ?TeacherHomepageSite._write_revision(instance.revision),
  'schedule_days': ?TeacherHomepageSite._write_scheduleDays(
    instance.scheduleDays,
  ),
  'schedule_enabled': instance.scheduleEnabled,
  'schedule_start_minute': ?TeacherHomepageSite._write_scheduleStartMinute(
    instance.scheduleStartMinute,
  ),
  'schedule_timezone': instance.scheduleTimezone,
  'schedule_window_minutes': ?TeacherHomepageSite._write_scheduleWindowMinutes(
    instance.scheduleWindowMinutes,
  ),
  'school_id': instance.schoolId,
  'updated_at': ?TeacherHomepageSite._write_updatedAt(instance.updatedAt),
};
