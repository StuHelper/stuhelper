// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'visit_receipt.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

VisitReceipt _$VisitReceiptFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['course_id'],
    requiredKeys: const ['course_id'],
    disallowNullValues: const ['course_id'],
  );
  return VisitReceipt(courseId: json['course_id'] as String);
}

Map<String, dynamic> _$VisitReceiptToJson(VisitReceipt instance) =>
    <String, dynamic>{'course_id': instance.courseId};
