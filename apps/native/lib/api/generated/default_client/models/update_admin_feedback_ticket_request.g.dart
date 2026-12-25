// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_admin_feedback_ticket_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateAdminFeedbackTicketRequest _$UpdateAdminFeedbackTicketRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'assignee_id',
      'expected_revision',
      'internal_note',
      'reason',
      'related_task_id',
      'state',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'assignee_id',
      'expected_revision',
      'internal_note',
      'reason',
      'related_task_id',
      'state',
    ],
  );
  return UpdateAdminFeedbackTicketRequest(
    assigneeId: json['assignee_id'] as String?,
    expectedRevision: UpdateAdminFeedbackTicketRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    internalNote: json['internal_note'] as String?,
    reason: json['reason'] as String?,
    relatedTaskId: json['related_task_id'] as String?,
    state: UpdateAdminFeedbackTicketRequest._read_state(json['state']),
  );
}

Map<String, dynamic> _$UpdateAdminFeedbackTicketRequestToJson(
  UpdateAdminFeedbackTicketRequest instance,
) => <String, dynamic>{
  'assignee_id': ?instance.assigneeId,
  'expected_revision':
      ?UpdateAdminFeedbackTicketRequest._write_expectedRevision(
        instance.expectedRevision,
      ),
  'internal_note': ?instance.internalNote,
  'reason': ?instance.reason,
  'related_task_id': ?instance.relatedTaskId,
  'state': ?UpdateAdminFeedbackTicketRequest._write_state(instance.state),
};
