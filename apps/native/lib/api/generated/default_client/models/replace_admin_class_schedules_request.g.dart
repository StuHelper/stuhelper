// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'replace_admin_class_schedules_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReplaceAdminClassSchedulesRequest _$ReplaceAdminClassSchedulesRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason', 'schedules'],
    requiredKeys: const ['expected_revision', 'schedules'],
    disallowNullValues: const ['expected_revision', 'reason', 'schedules'],
  );
  return ReplaceAdminClassSchedulesRequest(
    expectedRevision: ReplaceAdminClassSchedulesRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
    schedules: (json['schedules'] as List<dynamic>)
        .map((e) => ClassScheduleInput.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ReplaceAdminClassSchedulesRequestToJson(
  ReplaceAdminClassSchedulesRequest instance,
) => <String, dynamic>{
  'expected_revision':
      ?ReplaceAdminClassSchedulesRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'reason': ?instance.reason,
  'schedules': instance.schedules.map((e) => e.toJson()).toList(),
};
