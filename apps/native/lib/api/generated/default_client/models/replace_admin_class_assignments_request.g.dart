// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'replace_admin_class_assignments_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReplaceAdminClassAssignmentsRequest
_$ReplaceAdminClassAssignmentsRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['assignments', 'reason'],
    requiredKeys: const ['assignments'],
    disallowNullValues: const ['assignments', 'reason'],
  );
  return ReplaceAdminClassAssignmentsRequest(
    assignments: (json['assignments'] as List<dynamic>)
        .map((e) => ClassAssignmentInput.fromJson(e as Map<String, dynamic>))
        .toList(),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ReplaceAdminClassAssignmentsRequestToJson(
  ReplaceAdminClassAssignmentsRequest instance,
) => <String, dynamic>{
  'assignments': instance.assignments.map((e) => e.toJson()).toList(),
  'reason': ?instance.reason,
};
