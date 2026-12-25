// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'teacher_homepage_submission_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TeacherHomepageSubmissionReceipt _$TeacherHomepageSubmissionReceiptFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['task_id'],
    requiredKeys: const ['task_id'],
    disallowNullValues: const ['task_id'],
  );
  return TeacherHomepageSubmissionReceipt(taskId: json['task_id'] as String);
}

Map<String, dynamic> _$TeacherHomepageSubmissionReceiptToJson(
  TeacherHomepageSubmissionReceipt instance,
) => <String, dynamic>{'task_id': instance.taskId};
