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
    allowedKeys: const ['reason', 'schedules'],
    requiredKeys: const ['schedules'],
    disallowNullValues: const ['reason', 'schedules'],
  );
  return ReplaceAdminClassSchedulesRequest(
    reason: json['reason'] as String?,
    schedules: (json['schedules'] as List<dynamic>)
        .map((e) => ClassScheduleInput.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ReplaceAdminClassSchedulesRequestToJson(
  ReplaceAdminClassSchedulesRequest instance,
) => <String, dynamic>{
  'reason': ?instance.reason,
  'schedules': instance.schedules.map((e) => e.toJson()).toList(),
};
