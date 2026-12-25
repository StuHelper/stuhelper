// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'trigger_admin_teacher_homepage_refresh_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TriggerAdminTeacherHomepageRefreshRequest
_$TriggerAdminTeacherHomepageRefreshRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['mode', 'reason', 'site_id'],
    requiredKeys: const ['mode'],
    disallowNullValues: const ['mode', 'reason', 'site_id'],
  );
  return TriggerAdminTeacherHomepageRefreshRequest(
    mode: TriggerAdminTeacherHomepageRefreshRequest._read_mode(json['mode']),
    reason: json['reason'] as String?,
    siteId: json['site_id'] as String?,
  );
}

Map<String, dynamic> _$TriggerAdminTeacherHomepageRefreshRequestToJson(
  TriggerAdminTeacherHomepageRefreshRequest instance,
) => <String, dynamic>{
  'mode': ?TriggerAdminTeacherHomepageRefreshRequest._write_mode(instance.mode),
  'reason': ?instance.reason,
  'site_id': ?instance.siteId,
};
