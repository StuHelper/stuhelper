// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'decide_admin_teacher_homepage_match_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DecideAdminTeacherHomepageMatchRequest
_$DecideAdminTeacherHomepageMatchRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'expected_revision', 'reason', 'teacher_id'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const [
      'action',
      'expected_revision',
      'reason',
      'teacher_id',
    ],
  );
  return DecideAdminTeacherHomepageMatchRequest(
    action: DecideAdminTeacherHomepageMatchRequest._read_action(json['action']),
    expectedRevision:
        DecideAdminTeacherHomepageMatchRequest._read_expectedRevision(
          json['expected_revision'],
        ),
    reason: json['reason'] as String?,
    teacherId: json['teacher_id'] as String?,
  );
}

Map<String, dynamic> _$DecideAdminTeacherHomepageMatchRequestToJson(
  DecideAdminTeacherHomepageMatchRequest instance,
) => <String, dynamic>{
  'action': ?DecideAdminTeacherHomepageMatchRequest._write_action(
    instance.action,
  ),
  'expected_revision':
      ?DecideAdminTeacherHomepageMatchRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'reason': ?instance.reason,
  'teacher_id': ?instance.teacherId,
};
