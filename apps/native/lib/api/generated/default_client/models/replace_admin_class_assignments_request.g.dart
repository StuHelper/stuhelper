// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'replace_admin_class_assignments_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReplaceAdminClassAssignmentsRequest
_$ReplaceAdminClassAssignmentsRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['assignments', 'expected_revision', 'reason'],
    requiredKeys: const ['assignments', 'expected_revision'],
    disallowNullValues: const ['assignments', 'expected_revision', 'reason'],
  );
  return ReplaceAdminClassAssignmentsRequest(
    assignments: (json['assignments'] as List<dynamic>)
        .map((e) => ClassAssignmentInput.fromJson(e as Map<String, dynamic>))
        .toList(),
    expectedRevision:
        ReplaceAdminClassAssignmentsRequest._read_expectedRevision(
          json['expected_revision'],
        ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ReplaceAdminClassAssignmentsRequestToJson(
  ReplaceAdminClassAssignmentsRequest instance,
) => <String, dynamic>{
  'assignments': instance.assignments.map((e) => e.toJson()).toList(),
  'expected_revision':
      ?ReplaceAdminClassAssignmentsRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'reason': ?instance.reason,
};
